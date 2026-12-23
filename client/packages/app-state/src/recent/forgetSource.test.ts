import { expect, it } from "vitest";
import { forgetSource } from "./forgetSource.ts";
import { artifactOpened, linkOpened, parseRecent } from "./recent.ts";
import { RecentStore } from "./store.ts";

it("drops what was opened on that source, keeps the rest, and saves it", async () => {
  let kept: string | null = null;
  const recent = new RecentStore({ shelf: { read: () => kept, write: (raw) => void (kept = raw) } });
  await recent.load();
  recent.opened(linkOpened("https://home/p/x", "Link")!);
  for (const source of ["home", "work", ""])
    recent.opened(artifactOpened({ source, origin: `https://${source || "web"}`, where: source, id: "1", title: source || "web" }));
  forgetSource(recent, "home");
  await Promise.resolve();
  expect(
    parseRecent(kept)
      .map((e) => e.title)
      .sort(),
  ).toEqual(["Link", "web", "work"]);
});
