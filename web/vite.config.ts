import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// The production build is served by the Go server on the same origin, so the
// app uses relative /api and /ws URLs. These proxies only affect `npm run dev`.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // The shared duel interface declares React as a peer dependency, but it also
  // has its own node_modules for development. Force every import to the app's
  // single React copy so hooks do not crash with "reading 'useState' of null".
  resolve: {
    dedupe: ["react", "react-dom"],
  },
  server: {
    port: 5174,
    proxy: {
      "/api": {
        target: "http://localhost:3001",
        changeOrigin: false,
        secure: false,
      },
      "/ws": {
        target: "ws://localhost:3001",
        ws: true,
      },
    },
  },
});
