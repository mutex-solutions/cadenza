import { describe, expect, it } from "vitest";
import { chipLine, pickSection, settingsGroups, sourceName } from "./sections.ts";

const ctx = { name: "Home", mode: "local", notifications: true, sources: false };
const keys = (g: ReturnType<typeof settingsGroups>) => g.map((x) => [x.title, x.sections.map((s) => s.key)]);

describe("Settings sections", () => {
  it("groups this browser, then the source by name", () => {
    expect(keys(settingsGroups(ctx))).toEqual([
      ["This browser", ["appearance", "keyboard", "sync"]],
      ["Home", ["clients", "access", "sharing", "notifications", "server"]],
    ]);
  });

  it("in Public mode adds People and calls the last section Account; leaves out what isn't set up", () => {
    expect(keys(settingsGroups({ ...ctx, mode: "public", notifications: false, sources: true }))).toEqual([
      ["This browser", ["appearance", "keyboard", "sync", "web-sources"]],
      ["Home", ["clients", "access", "sharing", "people", "account"]],
    ]);
  });

  it("opens a section by its key or by an old link's id", () => {
    const groups = settingsGroups(ctx);
    expect(pickSection(groups, "sharing")?.key).toBe("sharing");
    expect(pickSection(groups, "machines")?.key).toBe("clients");
    expect(pickSection(groups, "devices")?.key).toBe("clients");
    expect(pickSection(groups, "data")?.key).toBe("server");
    expect(pickSection(groups, "sources")?.key).toBe("sharing");
    expect(pickSection(groups, "account")?.key).toBe("server");
    expect(pickSection(settingsGroups({ ...ctx, mode: "public" }), "server")?.key).toBe("account");
    expect(pickSection(groups, "people")).toBeNull();
    expect(pickSection(groups, "nope")).toBeNull();
    expect(pickSection(groups, "")).toBeNull();
  });

  it("names Cadenza Hosted on its own address", () => {
    expect(sourceName("Home", "cadenza.mutex.solutions")).toBe("Cadenza Hosted");
    expect(sourceName("Studio", "cadenza.mutex.solutions")).toBe("Studio");
    expect(sourceName("Home", "192.168.1.5")).toBe("Home");
  });

  it("writes the header chip", () => {
    expect(chipLine("Home", "192.168.1.5:7380", "local")).toBe("Home · 192.168.1.5:7380 · Local mode");
    expect(chipLine("Cadenza Hosted", "cadenza.mutex.solutions", "public")).toBe("Cadenza Hosted · cadenza.mutex.solutions · Public mode");
    expect(chipLine("Home", "h:1", "")).toBe("Home · h:1");
  });
});
