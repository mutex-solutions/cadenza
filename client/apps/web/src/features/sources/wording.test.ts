import { describe, expect, it } from "vitest";
import { bandLine, modeName, statusWord } from "./wording.ts";

const now = 10 * 3600_000;

describe("bandLine", () => {
  it("names the host, the mode and what needs you", () => {
    expect(bandLine({ host: "cadenza.acme.dev", mode: "public", status: "ok", needs: 2, total: 9 }, now)).toBe(
      "cadenza.acme.dev · Public · 2 need you",
    );
    expect(bandLine({ host: "h", mode: "local", status: "ok", needs: 1, total: 9 }, now)).toBe("h · Local · 1 needs you");
    expect(bandLine({ host: "h", mode: "local", status: "ok", needs: 0, total: 9 }, now)).toBe("h · Local");
    expect(bandLine({ host: "h", mode: "local", status: "ok", needs: 0, total: 0 }, now)).toBe("h · Local · nothing yet");
  });
  it("says when a source is signed out or can't be reached", () => {
    expect(bandLine({ host: "h", status: "signed-out", needs: 3, total: 3 }, now)).toBe("h · Signed out");
    expect(bandLine({ host: "h", status: "offline", needs: 0, total: 3, lastOk: now - 2 * 3600_000 }, now)).toBe(
      "h · can't reach it · last updated 2 h ago",
    );
    expect(bandLine({ host: "h", status: "offline", needs: 0, total: 3 }, now)).toBe("h · can't reach it");
  });
  it("leaves counts out while loading", () => {
    expect(bandLine({ host: "h", mode: "public", status: "loading", needs: 0, total: 0 }, now)).toBe("h · Public");
  });
});

describe("modeName and statusWord", () => {
  it("capitalizes the mode", () => {
    expect(modeName("public")).toBe("Public");
    expect(modeName(undefined)).toBe("");
  });
  it("words each status", () => {
    expect(statusWord("signed-out")).toBe("Signed out");
    expect(statusWord("offline")).toBe("Can't reach it");
    expect(statusWord("ok")).toBe("");
  });
});
