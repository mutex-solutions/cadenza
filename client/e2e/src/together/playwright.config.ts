// Several agents, browsers and CLIs on one server, each case on SQLite and on Postgres. scripts/e2e-together.sh runs it.
import { join } from "node:path";
import { defineConfig, devices } from "@playwright/test";
import { e2eDir } from "../paths.ts";
import type { TogetherOptions } from "./fixtures.ts";

const ci = !!process.env.CI;

export default defineConfig<TogetherOptions>({
  globalSetup: "../build.ts",
  outputDir: join(e2eDir, "test-results/together"),
  fullyParallel: true,
  forbidOnly: ci,
  // Never retried: a case that fails one time in ten has found a race.
  retries: 0,
  workers: ci ? 2 : 6,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: ci ? [["github"], ["list"]] : [["list"]],
  use: { ...devices["Desktop Chrome"], viewport: { width: 1280, height: 800 }, trace: "retain-on-failure", screenshot: "only-on-failure" },
  projects: [
    { name: "sqlite", use: { database: "sqlite" } },
    { name: "postgres", use: { database: "postgres" } },
  ],
});
