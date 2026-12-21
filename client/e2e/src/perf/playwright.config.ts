// One Chromium worker shares the dense seed and never competes with another sample.
import { join } from "node:path";
import { defineConfig } from "@playwright/test";
import { e2eDir } from "../paths.ts";

export default defineConfig({
  workers: 1,
  forbidOnly: !!process.env.CI,
  outputDir: join(e2eDir, "test-results/perf"),
  timeout: 600_000,
  reporter: "list",
  use: { actionTimeout: 10_000, serviceWorkers: "block" },
});
