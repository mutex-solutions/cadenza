import { defineConfig, devices } from "@playwright/test";

const ci = !!process.env.CI;

// The test guide (design/test-guide.html) as Playwright tests against a real
// cadenza-server with the web app built in. Global setup builds them
// (`make web build`) unless CADENZA_E2E_PREBUILT=1; each worker starts its
// own server on SQLite and seeds the mock's scenario through the real CLI.
export default defineConfig({
  testDir: "specs",
  globalSetup: "./src/build.ts",
  fullyParallel: true,
  forbidOnly: ci,
  retries: ci ? 1 : 0,
  workers: ci ? 2 : undefined,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  reporter: ci ? [["github"], ["list"], ["html", { open: "never" }]] : [["list"]],
  use: {
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "off",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1280, height: 800 } } }],
});
