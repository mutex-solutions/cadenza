import { expect, it } from "vitest";
import { mayTry } from "./offlineHint.ts";

it("lets an explicit action try once even when the browser says offline", () => {
  expect(mayTry(false, true, "https://cadenza.example.com", "https://cadenza.example.com")).toBe(true);
  expect(mayTry(false, true, "", "http://192.168.1.20:7380")).toBe(true);
});

it("lets automatic work ask a local or private server even when the browser says offline", () => {
  for (const url of [
    "http://localhost:7380",
    "http://127.0.0.1:7380",
    "http://[::1]:7380",
    "http://192.168.1.20:7380",
    "http://10.0.0.5:7380",
    "http://box.local:7380",
  ]) {
    expect(mayTry(false, false, url, "https://cadenza.example.com")).toBe(true);
  }
  expect(mayTry(false, false, "", "http://localhost:7380")).toBe(true);
  expect(mayTry(false, false, "", "http://192.168.1.20:7380")).toBe(true);
});

it("keeps automatic work away from a public server while the browser says offline", () => {
  expect(mayTry(false, false, "https://cadenza.example.com", "https://cadenza.example.com")).toBe(false);
  expect(mayTry(false, false, "", "https://cadenza.example.com")).toBe(false);
  expect(mayTry(true, false, "https://cadenza.example.com", "https://cadenza.example.com")).toBe(true);
});
