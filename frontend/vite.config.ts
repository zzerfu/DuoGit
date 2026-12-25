import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// https://vitejs.dev/config/
// Note: We omit @wailsio/runtime's Vite plugin because in Vite 8 (Rolldown) it
// introduces a circular module evaluation order (@wailsio/runtime -> eventcreate
// -> domain/models -> @wailsio/runtime) that crashes at startup with
// "Cannot read properties of undefined (reading 'createFrom')".
// bindings/events/index.ts already imports eventcreate.ts directly in acyclic order.
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [react(), tailwindcss()],
});
