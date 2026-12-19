import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import tailwindcss from "@tailwindcss/vite";
import { VitePWA } from "vite-plugin-pwa";

// Generate service worker for installable PWA while keeping /api/* uncached.
const plugins = [
  tailwindcss(),
  vue(),
  VitePWA({
    registerType: "prompt",
    injectRegister: false,
    manifest: false,
    workbox: {
      globPatterns: ["**/*.{js,css,html,ico,png,woff2,webmanifest}", "assets/logo.svg"],
      maximumFileSizeToCacheInBytes: 5 * 1024 * 1024,
      cleanupOutdatedCaches: true,
      navigateFallback: "/index.html",
      navigateFallbackDenylist: [/^\/api\//],
    },
  }),
];

// Instrument for coverage when COVERAGE=1 is set (make e2e-coverage).
// Keeps dev server fast for normal e2e runs.
if (process.env.COVERAGE === "1") {
  const istanbul = (await import("vite-plugin-istanbul")).default;
  plugins.push(
    istanbul({
      include: "src/**/*",
      exclude: ["node_modules", "dist"],
      extension: [".js", ".vue"],
      cypress: false,
      forceBuildInstrument: true,
    }),
  );
}

export default defineConfig({
  plugins,
  server: {
    port: parseInt(process.env.VITE_PORT || "5173"),
    proxy: {
      "/api": process.env.BACKEND_PORT
        ? `http://localhost:${process.env.BACKEND_PORT}`
        : process.env.API_PROXY_TARGET ||
          process.env.VITE_API_BASE ||
          "http://localhost:8080",
    },
  },
});
