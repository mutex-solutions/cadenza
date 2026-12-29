import { describe, expect, it } from "vitest";
import { EMPTY_FILTER, pick, type SourceLibrary } from "@cadenza/app-state";
import { whereOptions, whereValue } from "./where";

function lib(id: string, name: string, signedIn: boolean, machines: string[]): SourceLibrary {
  return {
    source: { id, name, host: `${id}.example.com`, mode: "Local" },
    signedIn,
    reachable: true,
    items: [],
    machines: machines.map((m) => ({ id: m, name: m, online: true })),
  };
}

describe("whereOptions", () => {
  it("lists only machines when there is one source", () => {
    expect(whereOptions([lib("home", "Home", true, ["vm0", "laptop"])]).map((o) => o.label)).toEqual(["All", "vm0", "laptop"]);
  });

  it("names each source before its machines, and a signed-out one can't be picked", () => {
    const opts = whereOptions([lib("home", "Home", true, ["vm0"]), lib("mutex", "Mutex", false, ["build-1"])]);
    expect(opts).toEqual([
      { value: "all", label: "All" },
      { value: "src:home", label: "Home", disabled: false },
      { value: "m:home:vm0", label: "vm0" },
      { value: "src:mutex", label: "Mutex", disabled: true },
    ]);
  });
});

describe("whereOptions with two servers on one computer", () => {
  it("gives each the address, since their names match", () => {
    const at = (host: string): SourceLibrary => ({ ...lib(host, "Cadenza", true, []), source: { id: host, name: "Cadenza", host } });
    const opts = whereOptions([at("192.168.1.5:8080"), at("192.168.1.5:9090")]);
    expect(opts.filter((o) => o.value.startsWith("src:")).map((o) => o.hint)).toEqual(["192.168.1.5:8080", "192.168.1.5:9090"]);
  });
});

describe("whereValue", () => {
  it.each(["all", "src:home", "m:home:vm0"])("round-trips %s through pick", (v) => {
    expect(whereValue(pick(EMPTY_FILTER, "where", v).where)).toBe(v);
  });
});
