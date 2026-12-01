import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

// In development the API is proxied to the local gateway, so the panel and the
// API share an origin. In production serve dist/ behind the same host as /v1,
// or build with VITE_API_BASE_URL pointing at the gateway.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, ".", "VITE_");
  const gateway = env.VITE_GATEWAY || "http://localhost:8080";
  return {
    plugins: [react()],
    server: {
      port: 5173,
      proxy: {
        "/v1": { target: gateway, changeOrigin: true },
        "/media": { target: gateway, changeOrigin: true },
      },
    },
  };
});
