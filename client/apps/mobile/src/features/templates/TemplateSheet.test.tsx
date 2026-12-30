import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { SAMPLES } from "@cadenza/app-state";
import type { CatalogEntry } from "@cadenza/app-transport/api";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { screenReaderProblems } from "../../test/a11y";
import { TemplateSheet } from "./TemplateSheet";

jest.mock("../artifact/PostWebView", () => ({ PostWebView: () => null }));

const HOME = aSource("http://cz.local", "Home");
const block = (name: string): CatalogEntry => ({ kind: "block", name, version: 1, group: "blocks", source: "builtin", use_for: "" });
const own: CatalogEntry = { ...block("week-card"), group: "yours", source: "agent", use_for: "Every Monday" };

let frames: (() => void)[] = [];
beforeEach(() => {
  frames = [];
  jest.spyOn(globalThis, "requestAnimationFrame").mockImplementation((f) => frames.push(() => f(0)));
});
afterEach(() => {
  jest.restoreAllMocks();
});
const frame = () => act(() => frames.splice(0).forEach((f) => f()));
const all = async () => {
  while (frames.length) await frame();
};
const picture = { includeHiddenElements: true };

async function browse(items: CatalogEntry[]) {
  const { client, call } = fakeClient({ catalog: { recent: [], items } });
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
  await render(
    <InSource client={client} sourceId={HOME.id}>
      <TemplateSheet places={[HOME]} onSource={jest.fn()} onClose={jest.fn()} />
    </InSource>,
    { wrapper: Wrapper },
  );
  await fireEvent.press(await screen.findByText("Browse all"));
  return call;
}

it("names the template destination even when its namesake is signed out", async () => {
  const { client } = fakeClient({
    catalog: { recent: [own], items: [own] },
    "catalog-item": { entry: own, definition: { fields: [{ name: "day", type: "text" }] }, versions: [], used_in: [] },
  });
  const { Wrapper } = shellOf([HOME, aSource("https://other.test", "Home")], { signedIn: [HOME.id], client });
  await render(
    <InSource client={client} sourceId={HOME.id}>
      <TemplateSheet places={[HOME]} onSource={jest.fn()} onClose={jest.fn()} />
    </InSource>,
    { wrapper: Wrapper },
  );
  const card = await screen.findByRole("button", { name: "Week card, Block, Every Monday" });
  await all();
  await fireEvent.press(card);
  expect(await screen.findByText(/Only you can see it in Home \(cz\.local\)/)).toBeTruthy();
});

describe("the cards of templates and blocks", () => {
  it("shows how each block looks when it is filled, from the one answer of the catalog", async () => {
    const call = await browse(Object.keys(SAMPLES).map(block));
    await all();
    for (const words of [
      "Fewer steps to pay",
      "12,840",
      "Budget 2027.xlsx",
      "The new start screen",
      "Company",
      "Draft",
      "People have it sooner",
    ])
      expect(screen.getAllByText(words, picture).length).toBeGreaterThan(0);
    expect(call.mock.calls.filter(([name]) => name === "catalog")).toHaveLength(1);
    expect(call.mock.calls.filter(([name]) => name !== "catalog" && name !== "version")).toEqual([]);
  });
  it("shows and finds a block by the title somebody gave it, and names those that read the same", async () => {
    const titled = { ...own, name: "the-tuan", title: "Thẻ tuần" };
    await browse([titled, { ...titled, name: "the-hai" }, { ...own, title: "Báo cáo" }]);
    await all();
    expect(screen.getAllByText("Thẻ tuần")).toHaveLength(2);
    expect(screen.getByText("Block · the-hai")).toBeTruthy();
    for (const q of ["bao cao", "Báo", "week-card"]) {
      await fireEvent.changeText(screen.getByLabelText("Search templates and blocks"), q);
      expect(screen.getByText("Báo cáo")).toBeTruthy();
      expect(screen.queryByText("Thẻ tuần")).toBeNull();
    }
  });
  it("draws a template from the sample its source sends", async () => {
    const html = "<style>b{}</style><section><b>What changed</b><br>Search is **quick** now</section>";
    await browse([{ ...block("release-notes"), kind: "template", html }]);
    await all();
    expect(screen.getByText("What changed", picture)).toBeTruthy();
    expect(screen.getByText("Search is quick now", picture)).toBeTruthy();
  });
  it("draws two cards in a frame, so sixty don't hold up a finger or the keyboard", async () => {
    await browse(
      Array.from({ length: 60 }, (_, i) => ({
        ...block("list"),
        kind: "template",
        name: `t${i}`,
        html: `<section><b>L</b><br>Words ${i}</section>`,
      })),
    );
    const drawn = () => screen.queryAllByText(/^Words /, picture).length;
    expect(screen.getAllByRole("button", { name: /^T\d+, Template/ })).toHaveLength(60);
    expect(drawn()).toBe(0);
    await frame();
    expect(drawn()).toBe(2);
    expect(screen.getByText("Words 0", picture)).toBeTruthy();
    await frame();
    expect(drawn()).toBe(4);
    await all();
    expect(drawn()).toBe(60);
  });
  it("is one button that says what it is, with nothing of the picture read out", async () => {
    await browse([own, block("list")]);
    await all();
    expect(screen.getByRole("button", { name: "Week card, Block, Every Monday" })).toBeTruthy();
    expect(screen.queryByText("Fewer steps to pay")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
});
