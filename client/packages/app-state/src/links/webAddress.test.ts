import { expect, it } from "vitest";
import { webAddress } from "./webAddress.ts";

it("keeps http and https addresses as they are, also on the local network", () => {
  for (const a of ["https://x.test", "HTTPS://x.test/a?b#c", "http://127.0.0.1:7380/f/1", "http://[::1]/x"]) expect(webAddress(a)).toBe(a);
});

it("is empty for every other scheme, a path, and what is no address", () => {
  const others = ["javascript:alert(1)", " javascript:alert(1)", "file:///etc/x", "data:text/html,x", "intent://x#Intent;end", "tel:123"];
  for (const a of [
    ...others,
    "cadenza://open?url=https://x.test",
    "/terms",
    "//x.test",
    "https://",
    "https:///x",
    "",
    undefined,
    null,
    7,
  ]) {
    expect(webAddress(a), String(a)).toBe("");
  }
  expect(webAddress(`https://x.test/${"a".repeat(4096)}`)).toBe("");
});
