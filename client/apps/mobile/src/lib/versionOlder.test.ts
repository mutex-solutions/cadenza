import { expect, it } from "vitest";
import { versionOlder } from "./versionOlder";

it.each([
  ["0.3.3", "0.4.0", true],
  ["0.9.9", "0.10.0", true],
  ["0.10.0", "0.9.9", false],
  ["0.3.3", "0.3.3", false],
  ["0.3", "0.3.1", true],
  ["1", "1.0.0", false],
  ["v0.3.3", "0.3.4", true],
  ["0.3.3-rc.1", "0.3.3", false],
  ["0.3.3-dev", "0.4.0", false],
  ["0.3.3-5-gabc1234-dev", "0.4.0", false],
  ["unknown", "0.4.0", false],
  [null, "0.4.0", false],
  ["0.3.3", "", false],
  ["0.3.3", undefined, false],
  ["0.3.3", "newest", false],
])("%s is older than %s: %s", (version, minimum, older) => {
  expect(versionOlder(version, minimum)).toBe(older);
});
