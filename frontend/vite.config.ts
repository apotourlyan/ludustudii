import { execFileSync } from "node:child_process";
import path from "node:path";
import { styleText } from "node:util";

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { msw } from "msw/vite";
import { defineConfig, type Plugin } from "vite";

// The mode of `npm run dev:mock`, where a fake backend answers the client
// app's API requests in the browser (ADR 0032).
const MOCK_MODE = "mock";

const PORT = 5173;

// The app's version, which its error reports carry (ADR 0057): the short
// hash of the commit it's built from, or "dev" where Git or the checkout
// isn't there.
function appVersion(): string {
  try {
    return execFileSync("git", ["rev-parse", "--short", "HEAD"], {
      cwd: import.meta.dirname,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).trim();
  } catch {
    return "dev";
  }
}

// Prints the client app's address on the host, which the devcontainer passes
// in LUDUS_VITE_URL, instead of the container's own: each clone has its own
// host name and port there (README: Running several clones at once). It leads
// to PORT, so a server on another port, such as the browser tests', prints
// Vite's addresses, as does one without the variable.
function hostUrl(): Plugin {
  return {
    name: "host-url",
    configureServer(server) {
      const url = process.env.LUDUS_VITE_URL;
      if (!url) {
        return;
      }
      const printUrls = server.printUrls.bind(server);
      server.printUrls = () => {
        const local = server.resolvedUrls?.local[0];
        if (local === undefined || new URL(local).port !== String(PORT)) {
          printUrls();
          return;
        }
        server.config.logger.info(
          `  ${styleText("green", "➜")}  ${styleText("bold", "Local")}:   ${styleText("cyan", url)}`,
        );
      };
    },
  };
}

export default defineConfig(({ mode }) => ({
  define: {
    "import.meta.env.APP_VERSION": JSON.stringify(appVersion()),
  },
  plugins: [
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
    // Serves MSW's worker and its virtual:msw module, only in the mock mode.
    mode === MOCK_MODE && msw(),
    hostUrl(),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  // Vite's dependency scan doesn't follow virtual:msw. In the mock mode, it
  // is told what that module imports, so MSW is pre-bundled up front, as
  // one copy, rather than found on the first load, which reloads the page.
  // Elsewhere virtual:msw doesn't resolve, and the scan, which follows
  // main.tsx's import of the mock start-up module anyway, skips it and
  // MSW, which those modes never load, instead of failing or bundling them.
  optimizeDeps:
    mode === MOCK_MODE
      ? { include: ["msw/browser", "msw/experimental"] }
      : { exclude: ["virtual:msw", "msw", "openapi-msw"] },
  server: {
    host: "0.0.0.0", // Listen on all network interfaces inside devcontainer
    port: PORT,
    // No proxy in the mock mode, so even a request MSW lets through (while
    // HMR swaps modules, say) never reaches a backend.
    proxy:
      mode === MOCK_MODE
        ? undefined
        : {
            "/api": {
              target: "http://localhost:8080",
              changeOrigin: true,
            },
            // Only /docs and paths below it, not client routes such as
            // /docsets. The pattern is matched against the URL including its
            // query string.
            "^/docs([/?#]|$)": {
              target: "http://localhost:8080",
              changeOrigin: true,
            },
          },
  },
  build: {
    outDir: path.resolve(import.meta.dirname, "../backend/internal/infra/spa/dist"),
    emptyOutDir: true,
  },
}));
