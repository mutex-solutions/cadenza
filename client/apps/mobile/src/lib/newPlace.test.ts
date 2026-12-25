import { describe, expect, it } from "vitest";
import type { Source } from "@cadenza/app-state";
import { ASK_AGAIN, placeOfSource, startPlace } from "./newPlace";

function phone(signedIn: Record<string, boolean>) {
  const list: Source[] = Object.keys(signedIn).map((id) => ({ id, name: id, url: `https://${id}.test`, addedAt: 0 }));
  return { list, conns: Object.fromEntries(list.map((s) => [s.id, { signedIn: !!signedIn[s.id] }])) };
}

describe("where something new goes", () => {
  it("is asked with several sources and no choice", () => {
    expect(startPlace(phone({ home: true, work: true }), "")).toBeUndefined();
  });
  it("is the chosen source", () => {
    expect(startPlace(phone({ home: true, work: true }), placeOfSource("work"))).toBe("work");
  });
  it("isn't asked with one place, signed-out sources aside", () => {
    expect(startPlace(phone({ home: true }), "")).toBe("home");
    expect(startPlace(phone({ home: true, old: false }), "")).toBe("home");
    // A note could also stay on this phone only.
    expect(startPlace(phone({ home: true }), "", true)).toBeUndefined();
    expect(startPlace(phone({ home: true }), placeOfSource("home"), true)).toBe("home");
  });
  it("is asked again when the chosen source is signed out, even with one other left", () => {
    expect(startPlace(phone({ home: true, lab: true, work: false }), placeOfSource("work"))).toBeUndefined();
    expect(startPlace(phone({ home: true, work: false }), placeOfSource("work"))).toBeUndefined();
  });
  it("is asked again when the choice names no source here", () => {
    expect(startPlace(phone({ home: true, lab: true }), placeOfSource("gone"))).toBeUndefined();
    expect(startPlace(phone({ home: true }), placeOfSource("gone"))).toBeUndefined();
    expect(startPlace(phone({ home: true, lab: true }), "device")).toBeUndefined();
  });
  it("is asked again when the chosen source was removed, even with one other left", () => {
    expect(startPlace(phone({ home: true }), ASK_AGAIN)).toBeUndefined();
  });
  it("is nowhere with no source signed in", () => {
    expect(startPlace(phone({ home: false }), "")).toBeUndefined();
    expect(startPlace({ list: undefined, conns: {} }, "")).toBeUndefined();
  });
});
