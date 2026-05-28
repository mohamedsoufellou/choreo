import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "src"),
    },
  },
  build: {
    outDir: "../../internal/studio/assets/dist",
    emptyOutDir: true,
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:9080",
      "/ws": { target: "ws://127.0.0.1:9080", ws: true },
      "/reports": "http://127.0.0.1:9080",
    },
  },
});
