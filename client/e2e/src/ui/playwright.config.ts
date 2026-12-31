// Separate from the guide shards: seed each world once for all four views.
import { join } from "node:path";
import { defineConfig } from "@playwright/test";
import { e2eDir } from "../paths.ts";

export default defineConfig({
  workers: 1,
  forbidOnly: !!process.env.CI,
  outputDir: join(e2eDir, "test-results/ui"),
  timeout: 60_000,
  use: { reducedMotion: "reduce", actionTimeout: 5_000 },
  projects: [
    { name: "chromium" },
    // The iPhone's engine, for the page the phone shows an artifact in, for places and hints in web pages, and for rows by touch.
    { name: "webkit", testMatch: /(phone-\w+|page-places|page-hints|library-touch)\.spec\.ts$/, use: { browserName: "webkit" } },
  ],
});
