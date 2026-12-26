// @vitest-environment node
import { fileURLToPath } from "node:url";
import { isFileLoadingAllowed, resolveConfig } from "vite";
import { expect, it } from "vitest";

it("the dev server hands out the licences, and nothing else from outside client/", async () => {
  const web = fileURLToPath(new URL("..", import.meta.url));
  const config = await resolveConfig({ root: web, configFile: `${web}vite.config.ts`, logLevel: "silent" }, "serve");
  const root = fileURLToPath(new URL("../../../..", import.meta.url));
  const allowed = (file) => isFileLoadingAllowed(config, root + file);
  expect(allowed("client/packages/ui-web/src/index.ts")).toBe(true);
  expect(allowed("THIRD_PARTY_LICENSES")).toBe(true);
  expect(allowed("data/cadenza.db")).toBe(false);
});
