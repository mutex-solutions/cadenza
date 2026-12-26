import { describe, expect, it } from "vitest";
import { addSource, type Source } from "@cadenza/app-state";
import { routeLink } from "./route";

function list(): Source[] {
  const a = addSource([], "https://home.example.com", 1);
  if (!a.ok) throw new Error(a.error);
  const b = addSource(a.list, "https://cadenza.mutex.solutions", 2);
  if (!b.ok) throw new Error(b.error);
  return b.list;
}

describe("routeLink", () => {
  const sources = list();
  const signedIn = (id: string) => id === sources[0]?.id;

  it("opens an artifact on a source you're signed in to, from a web, legacy or cadenza:// link", () => {
    for (const link of [
      "https://home.example.com/a/abcd1234",
      "https://home.example.com/t/abcd1234",
      `cadenza://open?url=${encodeURIComponent("https://home.example.com/a/abcd1234")}`,
    ]) {
      expect(routeLink(link, sources, signedIn)).toEqual({ kind: "open", source: sources[0]?.id, id: "abcd1234" });
    }
  });

  it("keeps the version and page a link names", () => {
    const source = sources[0]?.id;
    expect(routeLink("https://home.example.com/a/abcd1234?post=p_1&page=plan&part=checks", sources, signedIn)).toEqual({
      kind: "open",
      source,
      id: "abcd1234",
      at: { post: "p_1", place: { page: "plan", part: "checks" } },
    });
    expect(routeLink("https://home.example.com/s/trip1234#plan", sources, signedIn)).toEqual({
      kind: "shared",
      source,
      slug: "trip1234",
      place: { page: "plan" },
    });
    expect(routeLink("https://cadenza.mutex.solutions/p/pub12345#plan", sources, signedIn)).toEqual({
      kind: "web",
      url: "https://cadenza.mutex.solutions/p/pub12345#plan",
    });
  });

  it("asks you to sign in where you're signed out or have no source", () => {
    expect(routeLink("https://cadenza.mutex.solutions/a/abcd1234", sources, signedIn)).toEqual({
      kind: "sign-in",
      origin: "https://cadenza.mutex.solutions",
      host: "cadenza.mutex.solutions",
    });
    expect(routeLink("https://other.example.org/a/abcd1234", sources, signedIn)).toMatchObject({
      kind: "sign-in",
      host: "other.example.org",
    });
  });

  it("opens a copy sent to you in the app, on the source that has it", () => {
    const home = sources[0]?.id;
    expect(routeLink("https://home.example.com/s/trip1234", sources, signedIn)).toEqual({ kind: "shared", source: home, slug: "trip1234" });
    expect(routeLink("http://192.168.1.5:8080/s/trip1234", sources, signedIn, home)).toEqual({
      kind: "shared",
      source: home,
      slug: "trip1234",
    });
    expect(routeLink("https://cadenza.mutex.solutions/s/trip1234", sources, signedIn)).toMatchObject({ kind: "sign-in" });
  });

  it("opens a link to somebody's artifact in the app on a source you're signed in to, and asks for the sign-in elsewhere", () => {
    expect(routeLink("https://home.example.com/l/tok_12345", sources, signedIn)).toEqual({
      kind: "door",
      source: sources[0]?.id,
      origin: "https://home.example.com",
      token: "tok_12345",
      url: "https://home.example.com/l/tok_12345",
    });
    expect(routeLink("https://cadenza.mutex.solutions/l/tok_12345", sources, signedIn)).toMatchObject({ kind: "sign-in" });
  });

  it("accepts a pasted Share address without the scheme like the web app", () => {
    expect(routeLink("home.example.com/l/tok_12345", sources, signedIn)).toMatchObject({ kind: "door", token: "tok_12345" });
  });

  it("opens public pages on the web", () => {
    expect(routeLink("https://cadenza.mutex.solutions/p/pub12345", sources, signedIn)).toEqual({
      kind: "web",
      url: "https://cadenza.mutex.solutions/p/pub12345",
    });
  });

  it("leaves sign-in returns to the sign-in, and refuses anything else", () => {
    expect(routeLink("cadenza://signin?code=c&state=s", sources, signedIn)).toEqual({ kind: "ignore" });
    expect(routeLink("not a link", sources, signedIn)).toEqual({ kind: "invalid" });
    expect(routeLink("https://home.example.com/settings", sources, signedIn)).toEqual({ kind: "invalid" });
  });
});
