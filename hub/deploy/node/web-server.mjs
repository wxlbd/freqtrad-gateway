import http from "node:http";
import fs from "node:fs";
import path from "node:path";

const distRoot = "/app/dist";
const gatewayHost = process.env.HUB_GATEWAY_HOST ?? "hub-gateway";
const gatewayPort = Number.parseInt(process.env.HUB_GATEWAY_PORT ?? "8081", 10);
const listenPort = Number.parseInt(process.env.PORT ?? "80", 10);

const contentTypes = new Map([
  [".css", "text/css; charset=utf-8"],
  [".html", "text/html; charset=utf-8"],
  [".ico", "image/x-icon"],
  [".js", "text/javascript; charset=utf-8"],
  [".json", "application/json; charset=utf-8"],
  [".png", "image/png"],
  [".svg", "image/svg+xml"],
]);

const server = http.createServer((request, response) => {
  if (!request.url) {
    response.writeHead(400).end("bad request");
    return;
  }

  if (request.url.startsWith("/api/hub/v1/")) {
    proxyHTTPRequest(request, response);
    return;
  }

  serveStaticAsset(request, response);
});

server.on("upgrade", (request, socket, head) => {
  if (!request.url?.startsWith("/api/hub/v1/ws")) {
    socket.end("HTTP/1.1 404 Not Found\r\n\r\n");
    return;
  }

  const upstream = http.request(buildGatewayOptions(request));

  upstream.on("upgrade", (upstreamResponse, upstreamSocket, upstreamHead) => {
    socket.write(serializeUpgrade(upstreamResponse));
    if (head.length > 0) {
      upstreamSocket.write(head);
    }
    if (upstreamHead.length > 0) {
      socket.write(upstreamHead);
    }
    socket.pipe(upstreamSocket).pipe(socket);
  });

  upstream.on("response", (upstreamResponse) => {
    socket.write(serializePlainResponse(upstreamResponse));
    socket.end();
  });

  upstream.on("error", () => {
    socket.end("HTTP/1.1 502 Bad Gateway\r\n\r\n");
  });

  upstream.end();
});

server.listen(listenPort, "0.0.0.0");

function proxyHTTPRequest(request, response) {
  const upstream = http.request(buildGatewayOptions(request), (upstreamResponse) => {
    response.writeHead(upstreamResponse.statusCode ?? 502, upstreamResponse.headers);
    upstreamResponse.pipe(response);
  });

  upstream.on("error", () => {
    response.writeHead(502).end("bad gateway");
  });

  request.pipe(upstream);
}

function buildGatewayOptions(request) {
  return {
    host: gatewayHost,
    port: gatewayPort,
    method: request.method,
    path: request.url,
    headers: { ...request.headers },
  };
}

function serveStaticAsset(request, response) {
  const pathname = new URL(request.url, "http://localhost").pathname;
  const targetPath = resolveAssetPath(pathname);
  const filePath = targetPath && fs.existsSync(targetPath) ? targetPath : path.join(distRoot, "index.html");
  const extension = path.extname(filePath);
  const contentType = contentTypes.get(extension) ?? "application/octet-stream";

  response.writeHead(200, { "Content-Type": contentType });
  fs.createReadStream(filePath).pipe(response);
}

function resolveAssetPath(pathname) {
  const relative = pathname === "/" ? "index.html" : pathname.replace(/^\/+/, "");
  const normalized = path.normalize(relative);
  const candidate = path.join(distRoot, normalized);

  if (!candidate.startsWith(distRoot)) {
    return undefined;
  }

  try {
    return fs.statSync(candidate).isFile() ? candidate : undefined;
  } catch {
    return undefined;
  }
}

function serializeUpgrade(response) {
  const statusLine = `HTTP/1.1 ${response.statusCode ?? 101} ${response.statusMessage ?? "Switching Protocols"}\r\n`;
  return `${statusLine}${serializeHeaders(response.headers)}\r\n`;
}

function serializePlainResponse(response) {
  const statusLine = `HTTP/1.1 ${response.statusCode ?? 502} ${response.statusMessage ?? "Bad Gateway"}\r\n`;
  return `${statusLine}${serializeHeaders(response.headers)}\r\n`;
}

function serializeHeaders(headers) {
  return Object.entries(headers)
    .flatMap(([key, value]) => {
      if (value === undefined) {
        return [];
      }

      if (Array.isArray(value)) {
        return value.map((item) => `${key}: ${item}\r\n`);
      }

      return `${key}: ${value}\r\n`;
    })
    .join("");
}
