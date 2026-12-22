// Runs before each browser test file (vitest.config.ts): starts the fake
// backend in the test page and isolates the tests from each other (ADR
// 0043).

import { afterAll, afterEach, beforeAll } from "vitest";
import { configure } from "vitest-browser-react/pure";

import { resetFakeStores } from "@/api/fake";
import { sessionClient } from "@/session";

import { fakeBackend } from "./fake-backend";
import { goOnline } from "./online";

// The app's styles, as main.tsx loads them, so views lay out and look as
// in the app: the virtualized list places its items, a dialog overlays.
import "../styles/global.css";

// As main.tsx renders the app.
configure({ reactStrictMode: true });

// Vitest runs the browser test files side by side, in pages of one origin,
// where a BroadcastChannel reaches every channel of its name: one file's
// login would reach another's listener for the app's tabs
// (src/session/session-channel.ts). Each file's channels get a name
// of their own, the app's with a suffix, so they reach only each other.
// Assigned rather than stubbed, so vi.unstubAllGlobals keeps it.
const NativeBroadcastChannel = globalThis.BroadcastChannel;
const fileChannelSuffix = crypto.randomUUID();
globalThis.BroadcastChannel = class extends NativeBroadcastChannel {
  constructor(name: string) {
    super(`${name}:${fileChannelSuffix}`);
  }
};

beforeAll(async () => {
  // Everything that isn't an API request, such as the modules Vite serves,
  // passes through; unhandledApiHandlers catches the API requests.
  await fakeBackend.start({ quiet: true, onUnhandledFrame: "bypass" });
});

// What a test seeded or changed doesn't reach the next one. Each test
// renders with its own query client (render.tsx), and vitest-browser-react
// unmounts what the last one rendered. The tab's one session client
// outlives a test, so its state starts over (ADR 0067).
afterEach(() => {
  fakeBackend.resetHandlers();
  resetFakeStores();
  sessionClient.reset();
  goOnline();
});

afterAll(async () => {
  await fakeBackend.stop();
});
