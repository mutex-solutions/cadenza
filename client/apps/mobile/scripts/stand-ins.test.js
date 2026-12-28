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

it("no screen may import what seals a key, and the rule says why; a test may", () => {
  const seal = "packages/key-card/src/seal.ts";
  expect(refusing(screen, seal)).toEqual(["phone-imports-sealing"]);
  expect(refusing("apps/web/src/features/keys/KeySettings.tsx", seal)).toEqual([]);
  expect(refusing("apps/mobile/src/features/keys/realParts.test.tsx", seal)).toEqual([]);
  const rule = forbidden.find((r) => r.name === "phone-imports-sealing");
  // Through another file too, as when the package's index names it.
  expect([rule.severity, rule.to.reachable, rule.comment]).toEqual(["error", true, expect.stringContaining("only make its code larger")]);
});
