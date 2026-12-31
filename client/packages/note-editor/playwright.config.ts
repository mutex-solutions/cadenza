import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.PORT ?? 4311);

// The editor alone in Chromium, at a desktop and a phone size, and in Firefox how words are handed over and where a press
// goes. Build first: `pnpm build`.
export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  timeout: 60_000,
  reporter: [["list"]],
  use: { baseURL: `http://127.0.0.1:${port}/`, trace: "retain-on-failure" },
  webServer: { command: "node scripts/serve.mjs", port, reuseExistingServer: true },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"], viewport: { width: 1280, height: 800 } } },
    { name: "phone", use: { ...devices["Pixel 7"] } },
    { name: "firefox", testMatch: ["words.spec.ts", "pictures.spec.ts"], use: { ...devices["Desktop Firefox"] } },
  ],
});
