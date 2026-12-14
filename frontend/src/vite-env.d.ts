/// <reference types="vite/client" />
/// <reference types="msw/vite/client" />

interface ImportMetaEnv {
  // The app's version, which error reports carry (ADR 0057): the short
  // hash of the commit it was built from, or "dev" outside a Git checkout.
  // Set at build time by vite.config.ts.
  readonly APP_VERSION: string;
}
