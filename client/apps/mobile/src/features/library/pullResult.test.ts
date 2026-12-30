import { describe, expect, it } from "vitest";
import type { SourceLibrary } from "@cadenza/app-state";
import { cantReach, pullResult } from "./pullResult";

const lib = (name: string, over: Partial<SourceLibrary> = {}): SourceLibrary => ({
  source: { id: name, name, host: `${name}.lan` },
  signedIn: true,
  reachable: true,
  items: [],
  machines: [],
  ...over,
});
const away = { reachable: false };

describe("cantReach", () => {
  it("names the one source, or says some", () => {
    expect(cantReach([lib("Home")])).toBeUndefined();
    expect(cantReach([lib("Home", away), lib("Work")])).toBe("Can't reach Home.");
    expect(cantReach([lib("Home", away), lib("Work", away)])).toBe("Can't reach some sources.");
  });
  it("leaves out sources you are signed out of", () => {
    expect(cantReach([lib("Home", { ...away, signedIn: false })])).toBeUndefined();
  });
});

describe("pullResult", () => {
  it("is Up to date only when every source answered", () => {
    expect(pullResult([lib("Home"), lib("Work")], null)).toBe("Up to date");
    expect(pullResult([lib("Home"), lib("Work", away)], null)).toBe("Can't reach Work.");
    expect(pullResult([lib("Home")], "Broken")).toBe("Broken");
  });
  it("is nothing when there was no source to ask", () => {
    expect(pullResult([], null)).toBeNull();
    expect(pullResult([lib("Home", { signedIn: false })], null)).toBeNull();
  });
});

it("identifies which of two namesakes is away", () => {
  const other = lib("Other", { source: { id: "other", name: "Home", host: "home.lan:9090" }, reachable: false });
  expect(cantReach([lib("Home"), other])).toBe("Can't reach Home (home.lan:9090).");
});
