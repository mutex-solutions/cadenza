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

it("no screen may import the phone that always unlocks; a test may", () => {
  expect(refusing("apps/mobile/src/features/keys/phone.test.tsx", "apps/mobile/src/test/keyPhone.ts")).toEqual([]);
  expect(refusing(screen, "apps/mobile/src/test/keyPhone.ts")).not.toEqual([]);
});
