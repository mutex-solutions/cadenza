import { expect, it } from "vitest";
import { packagesOf, requireListed } from "./licences.js";

it("names the packages of the files in the app's code once each, with their versions", () => {
  const versions = { "/r/node_modules/.pnpm/b@2/node_modules/b": "2.0.0", "/r/node_modules/.pnpm/a@1/node_modules/@s/a": "1.0.0" };
  const files = [
    "/r/apps/mobile/App.tsx",
    "\0polyfill:/x/node_modules/z/index.js",
    "/r/node_modules/.pnpm/b@2/node_modules/b/index.js",
    "/r/node_modules/.pnpm/b@2/node_modules/b/lib/x.js",
    "/r/node_modules/.pnpm/a@1/node_modules/@s/a/index.js",
  ];
  expect(packagesOf(files, (dir) => versions[dir])).toEqual(["@s/a@1.0.0", "b@2.0.0"]);
});

it("refuses a package that is not in the list, or is there in another version", () => {
  expect(() => requireListed(["a@1.0.0"], ["a@1.0.0", "b@1.0.0"])).not.toThrow();
  expect(() => requireListed(["a@1.0.0", "b@2.0.0", "c@1.0.0"], ["a@1.0.0", "b@1.0.0"])).toThrow("no licence for b@2.0.0, c@1.0.0.");
});
