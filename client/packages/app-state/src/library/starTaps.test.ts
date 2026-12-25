// Several quick taps on one star, answered in any order.
import { describe, expect, it } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { fakeLibrary, libItem } from "../test/library.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";
import { noAnswerText } from "./starTaps.ts";

const HOME = { id: "home", name: "Home", url: "http://cz.local", addedAt: 0 };
const NOW = 1_800_000_000_000;

/** A library whose star answers wait until the test gives them. */
async function setup() {
  const { client } = fakeLibrary([libItem("a1", { updated_at: NOW })]);
  const call = client.call.bind(client) as (n: string, o?: object) => Promise<unknown>;
  const waiting: { yes: () => void; no: (e: Error) => void }[] = [];
  (client as { call: unknown }).call = (n: string, o?: object) =>
    n === "star" || n === "unstar" ? new Promise<void>((yes, no) => void waiting.push({ yes, no })) : call(n, o);
  const store = new SourcesLibraryStore({ connections: [{ source: HOME, client }], now: () => NOW });
  await store.refresh();
  return { store, waiting, starred: () => !!store.getState().libs[0]?.items[0]?.starred };
}
const refusal = new ApiError("internal", "Broken", 500);

describe("starring again before the first answer", () => {
  it("lets the last tap count when the first answer comes last", async () => {
    const { store, waiting, starred } = await setup();
    const first = store.star("home", "a1", true);
    const second = store.star("home", "a1", false);
    waiting[1]?.yes();
    expect(await second).toBe("taken");
    waiting[0]?.yes();
    expect(await first).toBe("replaced");
    expect(starred()).toBe(false);
  });
  it("does not let an old refusal take the last star away, or show as an error", async () => {
    const { store, waiting, starred } = await setup();
    const taps = [true, false, true].map((on) => store.star("home", "a1", on));
    waiting[1]?.yes();
    waiting[2]?.yes();
    await taps[2];
    waiting[0]?.no(refusal);
    expect(await taps[0]).toBe("replaced");
    expect(starred()).toBe(true);
    expect(store.getState().error).toBeNull();
  });
  it.each([
    ["taken", "first", true],
    ["taken", "last", true],
    ["refused", "first", false],
    ["refused", "last", false],
  ] as const)("shows what the server has when the last tap is refused and the first, %s, is answered %s", async (how, when, has) => {
    const { store, waiting, starred } = await setup();
    const first = store.star("home", "a1", true);
    const second = store.star("home", "a1", false);
    const answerFirst = async () => {
      if (how === "taken") waiting[0]?.yes();
      else waiting[0]?.no(refusal);
      await first;
    };
    if (when === "first") await answerFirst();
    waiting[1]?.no(refusal);
    expect(await second).toEqual({ failed: refusal });
    if (when === "last") await answerFirst();
    expect(starred()).toBe(has);
  });
});

it("tells a change without an answer from a refused one", () => {
  expect(noAnswerText(new ApiError("offline", "This may have gone through.", 0))).toBe("This may have gone through.");
  expect(noAnswerText(refusal)).toBeUndefined();
});
