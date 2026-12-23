import { describe, expect, it } from "vitest";
import type { LinkResolution } from "@cadenza/app-transport/api";
import { linkOutcome, openInAppUrl, parseLink } from "./pastedLink.ts";

describe("parseLink", () => {
  it("reads every canonical address the way the server does", () => {
    expect(parseLink("https://c.example.com/a/t_81")).toEqual({
      host: "c.example.com",
      kind: "artifact",
      id: "t_81",
      url: "https://c.example.com/a/t_81",
    });
    expect(parseLink("  C.Example.com:8443/p/team-retro/ ")).toEqual({
      host: "c.example.com:8443",
      kind: "public",
      id: "team-retro",
      url: "https://c.example.com:8443/p/team-retro",
    });
    expect(parseLink("http://box.lan:7380/s/flow?x=1#top")?.url).toBe("http://box.lan:7380/s/flow");
    expect(parseLink("https://h.io/t/t_1")?.url).toBe("https://h.io/a/t_1");
    expect(parseLink(openInAppUrl("https://h.io/a/x"))?.url).toBe("https://h.io/a/x");
  });
  it("refuses anything else", () => {
    for (const bad of [
      "",
      "hello",
      "https://h.io/",
      "https://h.io/x/1",
      "https://h.io/a/1/2",
      "ftp://h.io/a/1",
      "https://u:p@h.io/a/1",
      "https://h.io/a/<b>",
    ]) {
      expect(parseLink(bad), bad).toBeNull();
    }
  });
});

describe("openInAppUrl", () => {
  it("wraps the link for the app", () => {
    expect(openInAppUrl("https://h.io/a/t_1")).toBe("cadenza://open?url=https%3A%2F%2Fh.io%2Fa%2Ft_1");
  });
});

describe("linkOutcome", () => {
  const r = (state: string, kind = "artifact"): LinkResolution => ({ state, kind, host: "h.io", id: "t_1", url: `https://h.io/a/t_1` });
  it("opens your own artifacts here and visits copies on their server", () => {
    expect(linkOutcome(r("open"))).toEqual({ open: "t_1" });
    expect(linkOutcome(r("open", "shared"))).toEqual({ visit: "https://h.io/a/t_1" });
    expect(linkOutcome(r("read_only", "public"))).toEqual({ visit: "https://h.io/a/t_1" });
  });
  it("never goes where a hostile server points: only to a Cadenza web link", () => {
    const gone = { message: "Not found, or not on this server" };
    for (const url of [
      "javascript:alert(1)//https://h.io/p/t_1",
      "data:text/html,x",
      "https://h.io/anything/else",
      "https://me@h.io/p/t_1",
      "",
    ]) {
      expect(linkOutcome({ ...r("open", "public"), url })).toEqual(gone);
      expect(linkOutcome({ ...r("read_only", "public"), url })).toEqual(gone);
    }
    expect(linkOutcome({ ...r("open"), id: "../../settings" })).toEqual(gone);
  });
  it("explains the rest in plain words", () => {
    expect(linkOutcome(r("sign_in"))).toEqual({ message: "Sign in to h.io to open this", signIn: true });
    expect(linkOutcome(r("other_host"))).toEqual({
      message: "h.io isn't one of your sources. Add it in Settings → Sources",
      otherHost: "h.io",
    });
    expect(linkOutcome(r("not_found"))).toEqual({ message: "Not found, or not on this server" });
  });

  it("offers to accept a /s link sent to you that waits for your OK", () => {
    expect(linkOutcome({ state: "pending", kind: "share", host: "h", id: "x", url: "u", share_id: "sh_1", title: "Plan" })).toEqual({
      pending: "sh_1",
      title: "Plan",
    });
  });
});
