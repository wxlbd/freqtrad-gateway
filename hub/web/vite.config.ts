import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const apiBaseURL = env.API_BASE_URL || "http://127.0.0.1:8081";

  return {
    plugins: [react()],
    server: {
      proxy: {
        "/api/hub": {
          target: apiBaseURL,
          changeOrigin: true,
          ws: true,
        },
      },
    },
  };
});
