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
});
