import { afterEach, describe, expect, it, vi } from "vitest";
import { getTrouble, keepPage } from "../../app/staleChunks.ts";
import { followSources, sawFile } from "./pictures.ts";
import { watchBlockedPictures } from "./blockedPictures.ts";

const A = "https://a.example";
const B = "https://b.example";
const FILES = "https://files.example";

/** The page under test is on this port, and another server's web app on the next. */
const NAME = `cadenza_sources_${location.port}`;
const OTHER = `cadenza_sources_${Number(location.port) + 1}`;

const cookie = (name = NAME) => new RegExp(`(?:^|; )${name}=([^;]*)`).exec(document.cookie)?.[1];

/** A registry with these servers, and the thumbnail each one's first row shows. */
function registry(urls: string[], enabled = true, thumb?: string, homeMode = "local", links_at?: object) {
  const client = { call: async () => ({ links_at }) };
  const items = [{}, { thumb_url: thumb }];
  return {
    getState: () => ({ enabled, homeMode, sources: urls.map((url) => ({ source: { id: url, url } })) }),
    scope: () => ({ client, library: { getState: () => ({ items }) } }),
  } as unknown as Parameters<typeof followSources>[0];
}

function blocked(blockedURI: string, effectiveDirective = "img-src") {
  document.dispatchEvent(Object.assign(new Event("securitypolicyviolation"), { blockedURI, effectiveDirective }));
}

afterEach(() => {
  for (const name of [NAME, OTHER]) document.cookie = `${name}=; path=/; max-age=0`;
});

describe("pictures of added servers", () => {
  it("names the added servers and where their files are, and forgets a removed one", () => {
    followSources(registry([A, B]));
    expect(cookie()).toBe(`${A}|${B}`);
    sawFile(A, `${A}/blob/x?sig=1`);
    sawFile(A, `${FILES}/x?sig=1`);
    sawFile("https://other.example", "https://elsewhere.example/x");
    sawFile(B, "not a link");
    expect(cookie()).toBe(`${A}+${FILES}|${B}`);
    followSources(registry([A, B]));
    expect(cookie()).toBe(`${A}+${FILES}|${B}`);
    followSources(registry([B]));
    expect(cookie()).toBe(B);
    followSources(registry([]));
    expect(cookie()).toBeFalsy();
  });

  it("learns where files are from the library's thumbnails", async () => {
    followSources(registry([A], true, `${FILES}/thumb?sig=1`));
    await vi.waitFor(() => expect(cookie()).toBe(`${A}+${FILES}`));
  });

  it("names no place that a server says it has no files at", async () => {
    const says = (files: string[]) => registry([A], true, `${FILES}/thumb?sig=1`, "local", { files, pages: [] });
    followSources(says(["https://other.example"]));
    await new Promise((done) => setTimeout(done, 0));
    expect(cookie()).toBe(A);
    followSources(says([FILES]));
    await vi.waitFor(() => expect(cookie()).toBe(`${A}+${FILES}`));
  });

  it("changes nothing while it is not known that this server allows other sources", () => {
    followSources(registry([A]));
    followSources(registry([], false, undefined, ""));
    expect(cookie()).toBe(A);
  });

  it("forgets every server once this one allows no other sources", () => {
    followSources(registry([A]));
    followSources(registry([], false));
    expect(cookie()).toBeFalsy();
  });

  it("leaves the list of a server on another port alone", () => {
    document.cookie = `${OTHER}=${B}; path=/`;
    followSources(registry([A]));
    expect(cookie()).toBe(A);
    followSources(registry([]));
    expect(cookie(OTHER)).toBe(B);
  });

  it("loads the page again only for a blocked picture from an address named since the page loaded", () => {
    followSources(registry([A]));
    const reload = vi.fn();
    watchBlockedPictures(reload);
    sawFile(A, `${FILES}/x`);
    blocked(`${A}/blob/x`); // the page's policy has it already
    blocked("https://elsewhere.example/pixel");
    blocked(`${FILES}/x`, "script-src-elem");
    blocked("data");
    expect(reload).not.toHaveBeenCalled();
    blocked(`${FILES}/x?sig=1`);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("leaves the reload for a blocked picture to a person who typed something", () => {
    const reload = vi.spyOn(location, "reload").mockImplementation(() => undefined);
    followSources(registry([A]));
    watchBlockedPictures();
    sawFile(A, `${FILES}/x`);
    blocked(`${FILES}/x`);
    expect(reload).toHaveBeenCalledTimes(1);
    keepPage();
    blocked(`${FILES}/x`);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(getTrouble()).toBe("reload");
    reload.mockRestore();
  });
});
