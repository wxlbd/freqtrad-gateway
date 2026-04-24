FROM golang:1.22-alpine AS builder
WORKDIR /src/hub
ARG TARGETOS=linux
ARG TARGETARCH

COPY hub/go.mod hub/go.sum ./
RUN go mod download

COPY hub/ ./
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -o /out/gateway ./cmd/gateway \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -o /out/seed-user ./cmd/seed-user \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -o /out/seed-bot ./cmd/seed-bot

FROM golang:1.22-alpine AS dev
ENV GOTOOLCHAIN=auto \
    GOBIN=/usr/local/bin \
    PATH=/usr/local/go/bin:/usr/local/bin:${PATH}
RUN go install github.com/air-verse/air@v1.61.5 \
    && ln -sf /usr/local/go/bin/go /usr/local/bin/go \
    && ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
WORKDIR /workspace/hub

FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /out/ /app/
