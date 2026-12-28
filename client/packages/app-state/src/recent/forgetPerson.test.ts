import { describe, expect, it } from "vitest";
import { forgetPerson } from "./forgetPerson.ts";
import { serializeRecent, type RecentEntry, type RecentOpen } from "./recent.ts";
import { artifactOpened } from "./opened.ts";
import { linkOpened } from "./recent.ts";
import { RecentStore } from "./store.ts";

const on = (source: string): RecentOpen => artifactOpened({ source, origin: `https://${source}`, where: source, id: "t1", title: source });
const link = (url: string) => linkOpened(url, url)!;
const opened = [
  on("work.example"),
  link("https://work.example/s/abc"),
  link("https://work.example/p/abc"),
  on("home.example"),
  link("https://else.example/p/abc"),
].map((e, i): RecentEntry => ({ ...e, openedAt: 10 - i }));

async function store() {
  const saved = { raw: serializeRecent(opened) };
  const recent = new RecentStore({ shelf: { read: () => saved.raw, write: (raw) => void (saved.raw = raw) } });
  await recent.load();
  return { recent, saved };
}

describe("forgetPerson", () => {
  it("drops what was opened on the source and at its address, and saves the rest", async () => {
    const { recent, saved } = await store();
    forgetPerson(recent, "work.example", true);
    expect(recent.getState().entries.map((e) => e.url)).toEqual(["https://home.example/a/t1", "https://else.example/p/abc"]);
    await Promise.resolve();
    expect(saved.raw).not.toContain("work.example");
  });

  it("drops everything once no source is signed in", async () => {
    const { recent } = await store();
    forgetPerson(recent, "work.example", false);
    expect(recent.getState().entries).toEqual([]);
  });
});
