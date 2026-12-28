import { afterEach, describe, expect, it, vi } from "vitest";
import { addLaterCalls } from "./laterCalls.ts";
import { learnNear, noWayTo } from "./noWayTo.ts";

const offline = (is: boolean) => vi.spyOn(navigator, "onLine", "get").mockReturnValue(!is);

afterEach(() => {
  vi.restoreAllMocks();
  addLaterCalls();
});

describe("noWayTo", () => {
  it("is sure only of a far server on an offline device", () => {
    offline(true);
    expect(noWayTo("https://cadenza.example.com")()).toBe(true);
    expect(noWayTo("http://192.168.1.5:8080")()).toBe(false);
    offline(false);
    expect(noWayTo("https://cadenza.example.com")()).toBe(false);
  });

  it("claims nothing before the rule has loaded: then the client asks the server first", () => {
    learnNear(undefined);
    offline(true);
    expect(noWayTo("https://cadenza.example.com")()).toBe(false);
  });
});
