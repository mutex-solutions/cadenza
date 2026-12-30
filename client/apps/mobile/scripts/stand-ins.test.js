import { createRequire } from "node:module";
import { expect, it } from "vitest";

const { forbidden } = createRequire(import.meta.url)("../../../.dependency-cruiser.cjs");

/** The rules that refuse an import of `to` in `from`; both are paths in client/. Only plain path rules are looked at. */
const refusing = (from, to) =>
  forbidden
    .filter((r) => r.from.path && r.to.path && !r.to.pathNot && !/\$\d/.test(r.to.path))
    .filter((r) => new RegExp(r.from.path).test(from) && !(r.from.pathNot && new RegExp(r.from.pathNot).test(from)))
    .filter((r) => new RegExp(r.to.path).test(to))
    .map((r) => r.name);

const screen = "apps/mobile/src/features/keys/KeySettings.tsx";

it("no screen may import the tools that check no signature", () => {
  expect(refusing(screen, "packages/key-card/src/test/trusting.ts")).toEqual(["key-test-tools-only-in-tests"]);
});

it("what seals a key loads only with the screens about keys", () => {
  const seal = "packages/key-card/src/seal.ts";
  expect(refusing("apps/mobile/src/features/keys/tools.ts", seal)).toEqual([]);
  for (const other of ["apps/mobile/App.tsx", "apps/mobile/src/features/library/LibraryScreen.tsx"])
    expect(refusing(other, seal)).toEqual(["keys-only-from-their-screens"]);
});
