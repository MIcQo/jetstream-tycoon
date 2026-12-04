import preact from "@preact/preset-vite";
import { defineConfig } from "vite";

import pkg from "./package.json" with { type: "json" };

export default defineConfig({
  plugins: [preact()],
  worker: { format: "es" },
  // World names are imported from content/i18n/world (outside web/); the dev
  // server may read only that folder besides the app itself.
  server: { fs: { allow: [".", "../content/i18n/world", "../content/world"] } },
  build: { target: "es2022", sourcemap: "hidden" }, // source maps are uploaded to Sentry, not served
  define: {
    "import.meta.env.VITE_APP_VERSION": JSON.stringify(pkg.version),
  },
});
