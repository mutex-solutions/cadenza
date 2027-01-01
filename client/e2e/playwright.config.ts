import { defineConfig, devices } from "@playwright/test";

const ci = !!process.env.CI;
// Set to local, public or hosted to run against that mode's running stack
// (scripts/modes/<mode>.sh; docs/maintainers/testing-modes.md) instead of a server per worker.
const mode = process.env.CADENZA_E2E_MODE;
// Set to a folder to take the docs' screenshots there (scripts/docs-screenshots.sh) instead of testing.
const docs = !!process.env.CADENZA_E2E_DOCS;

// The test guide as Playwright tests against a real cadenza-server with the web
// app built in. Global setup builds them (`make web build`) unless
// CADENZA_E2E_PREBUILT=1; each worker starts its own server on SQLite and seeds
// the scenario through the real CLI. Against a mode stack, the smoke spec and
// that mode's specs run on the one shared, already-seeded stack.
export default defineConfig({
  testDir: "specs",
  ...(docs
    ? { testMatch: ["docs/*.spec.ts"] }
    : mode
      ? { testMatch: ["smoke.spec.ts", `modes/${mode}.spec.ts`] }
      : { testIgnore: ["modes/**", "docs/**"] }),
  globalSetup: "./src/build.ts",
  fullyParallel: !mode,
  forbidOnly: ci,
  retries: ci ? 1 : 0,
  workers: mode ? 1 : ci ? 2 : undefined,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  reporter: ci ? [["github"], ["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "off",
    // The hosted rehearsal serves HTTPS from Caddy's local CA.
    ignoreHTTPSErrors: mode === "hosted",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1280, height: 800 } } },
    // Form posts, keyboard scrolling and focus recovery depend on each engine's Origin, referrer and focus rules, and
    // a script that failed to load on whether the engine asks for it again.
    ...(docs || mode
      ? []
      : [
          {
            name: "webkit",
            testMatch: [
              "another-server.spec.ts",
              "drawing-room.spec.ts",
              "other-servers-stay.spec.ts",
              "public-forms.spec.ts",
              "wide-table.spec.ts",
              "outage.spec.ts",
              "first-minutes.spec.ts",
              "first-read.spec.ts",
              "first-script.spec.ts",
              "note-delete.spec.ts",
              "many-pictures.spec.ts",
              "pictures-press.spec.ts",
              "same-picture.spec.ts",
              "offline-drawing.spec.ts",
              "offline-start.spec.ts",
              "row-keys.spec.ts",
              "row-press.spec.ts",
              "steady-rows.spec.ts",
              "narrow-reading.spec.ts",
              "pages.spec.ts",
              "engines.spec.ts",
              "page-again.spec.ts",
              "menu-row.spec.ts",
              "diagram-words.spec.ts",
              "table-limits.spec.ts",
              "keys-page.spec.ts",
              "early-keys.spec.ts",
              "early-note.spec.ts",
              "note-exit.spec.ts",
              "note-paste.spec.ts",
              "note-together.spec.ts",
              "note-tools.spec.ts",
              "ipv6.spec.ts",
              "settings-sync.spec.ts",
              "signout-away.spec.ts",
              // The iPhone draws an artifact with this engine.
              "own-scripts.spec.ts",
              "templates-closed.spec.ts",
              "templates-look.spec.ts",
              "templates.spec.ts",
            ],
            use: { ...devices["Desktop Safari"] },
          },
          {
            name: "firefox",
            testMatch: [
              "another-server.spec.ts",
              "drawing-room.spec.ts",
              "other-servers-stay.spec.ts",
              "attach.spec.ts",
              "many-pictures.spec.ts",
              "pictures-press.spec.ts",
              "same-picture.spec.ts",
              "share-steady.spec.ts",
              "engines.spec.ts",
              "page-again.spec.ts",
              "menu-row.spec.ts",
              "diagram-words.spec.ts",
              "table-limits.spec.ts",
              "early-keys.spec.ts",
              "early-note.spec.ts",
              "note-exit.spec.ts",
              "note-paste.spec.ts",
              "note-together.spec.ts",
              "note-tools.spec.ts",
              "first-minutes.spec.ts",
              "first-read.spec.ts",
              "first-script.spec.ts",
              "ipv6.spec.ts",
              "keys-page.spec.ts",
              "row-keys.spec.ts",
              "row-press.spec.ts",
              "settings-sync.spec.ts",
              "signout-away.spec.ts",
            ],
            use: {
              ...devices["Desktop Firefox"],
              // A page may read the clipboard without Firefox's own Paste button: no test can press that one.
              launchOptions: { firefoxUserPrefs: { "dom.events.testing.asyncClipboard": true } },
            },
          },
        ]),
  ],
});
