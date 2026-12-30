// Late answers in Share must not move a control that already accepts a press.
import { afterAll, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { Dimensions, StyleSheet } from "react-native";
import { held, openShare, PAGE, press, tab } from "../../test/share";

jest.mock("../../native/secureStore", () => ({ secureStore: { getItemAsync: async () => null } }));

const window = Dimensions.get("window");
beforeEach(() => Dimensions.set({ window: { ...window, width: 390, height: 844, fontScale: 1 } }));
afterAll(() => Dimensions.set({ window }));

const touch = (event: string, count: number) =>
  fireEvent(screen.getByTestId("share-sheet"), event, { nativeEvent: { touches: Array(count).fill({}) } });

const world = { mode: "public", sharing: {}, copies: [PAGE] };
const can = { set_pages: true, tell: true, match_email: true };
const name = { suggested: "mai", server: "work.test" };

// Jest doesn't run Yoga. Project the vertical space in this short, unscrolled sheet from the rendered styles.
// At 320 wide and double size Android measured two lines of hint and a 65-high empty input, above its minimum.
function room(...targets: string[]): Record<string, number> & { body: number } {
  const positions: Record<string, number> = {};
  type Node = ReturnType<typeof screen.getByTestId>;
  function height(node: Node, y: number): number {
    const s = StyleSheet.flatten(node.props.style) ?? {};
    if (s.position === "absolute") return 0;
    if (targets.includes(node.props.testID)) positions[node.props.testID] = y;
    const edge = s.borderWidth ?? 0;
    const padding = s.paddingVertical ?? s.padding ?? 0;
    const top = edge + (s.paddingTop ?? padding);
    let inside = 0;
    for (const child of node.children) {
      if (typeof child === "string") continue;
      if (s.flexDirection === "row") inside = Math.max(inside, height(child, y + top));
      else {
        if (inside) inside += s.gap ?? 0;
        inside += height(child, y + top + inside);
      }
    }
    const { width, fontScale } = Dimensions.get("window");
    const big = width === 320 && fontScale === 2;
    const lines = big && node.children[0] === "Tell people: @name or email" ? 2 : 1;
    const input = big && node.props.value === "" ? 65 : inside;
    const content = s.lineHeight ? lines * s.lineHeight * fontScale : input;
    const natural = top + content + edge + (s.paddingBottom ?? padding);
    return (s.marginTop ?? 0) + Math.max(s.minHeight ?? 0, s.height ?? natural) + (s.marginBottom ?? 0);
  }
  const body = height(screen.getByTestId("share-sheet-body"), 0);
  for (const id of targets) {
    expect(screen.getByTestId(id)).toBeEnabled();
    expect(positions[id]).toBeDefined();
  }
  return { body, ...positions };
}

it("keeps Publish still when Send a copy learns the sender's name", async () => {
  const handle = held<object>();
  await openShare({ over: { "share-host-handle": () => handle.promise } });
  expect(screen.getByRole("tab", { name: "Publish" })).toBeEnabled();
  const before = room("give-tabs");
  await touch("touchStart", 1);
  await act(async () => handle.resolve(name));
  expect(screen.getByTestId("seen-as")).toBeTruthy();
  expect(room("give-tabs")).toEqual(before);
  const change = screen.getByTestId("seen-as-change");
  await touch("touchEnd", 0);
  expect(screen.getByTestId("seen-as-change")).toBe(change);
});

it.each([
  ["can", 1],
  ["handle", 1],
  ["can", 2],
  ["handle", 2],
] as const)("keeps Change, Copy link and Public pages still across the %s answer at %ix", async (read, fontScale) => {
  Dimensions.set({ window: { ...Dimensions.get("window"), width: fontScale === 2 ? 320 : 390, fontScale } });
  const answer = held<object>();
  await openShare({ ...world, over: { [`share-host-${read}`]: () => answer.promise } });
  await tab("Publish");
  expect(screen.queryByTestId(read === "can" ? "page-tell" : "seen-as")).toBeNull();
  const targets = ["give-tabs", "page-change", "page-copy", "public-pages"];
  const before = room(...targets);
  await touch("touchStart", 1);
  await act(async () => answer.resolve(read === "can" ? can : name));
  expect(screen.getByTestId(read === "can" ? "page-tell" : "seen-as")).toBeTruthy();
  expect(room(...targets)).toEqual(before);
  const field = screen.getByTestId("share-to");
  await touch("touchEnd", 0);
  expect(screen.getByTestId("share-to")).toBe(field);
  await press("public-pages");
  expect(screen.getByTestId("page-c1")).toBeTruthy();
});

it("keeps the empty field out of touch, focus and screen reader navigation until it is available", async () => {
  const answer = held<object>();
  await openShare({ ...world, over: { "share-host-can": () => answer.promise } });
  await tab("Publish");
  expect(screen.queryByDisplayValue("")).toBeNull();
  const input = screen.getByDisplayValue("", { includeHiddenElements: true });
  expect(input.props).toMatchObject({ editable: false, focusable: false, accessible: false });
  expect(input).not.toBeVisible();
  expect(input.props.autoFocus).not.toBe(true);
  await act(async () => answer.resolve(can));
  expect(screen.getByDisplayValue("")).toBe(screen.getByTestId("share-to"));
  expect(screen.getByTestId("share-to")).toBeEnabled();
});

it.each([1, 2])("keeps the same room until the last touch ends when the destination cannot tell people at %ix", async (fontScale) => {
  Dimensions.set({ window: { ...Dimensions.get("window"), width: 320, fontScale } });
  const answer = held<object>();
  await openShare({ ...world, over: { "share-host-can": () => answer.promise } });
  await tab("Publish");
  const before = room("page-change", "page-copy", "public-pages");
  await touch("touchStart", 2);
  await act(async () => answer.resolve({ ...can, tell: false, set_pages: fontScale === 2 }));
  await touch("touchEnd", 1);
  expect(screen.queryByTestId("share-to")).toBeNull();
  expect(screen.queryByTestId("page-tell")).toBeNull();
  expect(room("page-change", "page-copy", "public-pages")).toEqual(before);
  await touch(fontScale === 2 ? "touchCancel" : "touchEnd", 0);
  expect(screen.queryByDisplayValue("", { includeHiddenElements: true })).toBeNull();
  const after = room("page-change", "page-copy", "public-pages");
  expect(after["page-change"]).toBeLessThan(before["page-change"]!);
  expect(after["page-copy"]! - after["page-change"]!).toBeLessThan(before["page-copy"]! - before["page-change"]!);
  await touch("touchStart", 1);
  expect(room("page-change", "page-copy", "public-pages")).toEqual(after);
});

it.each(["Publish", "Send a copy"])("gives back an unused sender row on %s after a press", async (pane) => {
  const handle = held<object>();
  await openShare({ over: { "share-host-handle": () => handle.promise } });
  if (pane === "Publish") await tab("Publish");
  const target = pane === "Publish" ? "page-copy" : "give-tabs";
  const before = room(target);
  await touch("touchStart", 1);
  await act(async () => handle.resolve({ handle: "reader", server: "work.test" }));
  expect(room(target)).toEqual(before);
  await touch("touchEnd", 0);
  expect(room(target).body).toBeLessThan(before.body);
});

it("offers Try again on Publish when the destination read aborts", async () => {
  let aborted = true;
  await openShare({
    ...world,
    over: {
      "share-host-can": () => {
        if (aborted) throw Object.assign(new Error("Stopped"), { name: "AbortError", stack: "" });
        return can;
      },
    },
  });
  await tab("Publish");
  expect(screen.getByTestId("page-copy")).toBeEnabled();
  expect(screen.queryByText("Try again")).toBeTruthy();
  const before = room("page-change", "page-copy", "public-pages");
  aborted = false;
  await touch("touchStart", 1);
  await press("host-can-again");
  expect(screen.getByTestId("page-tell")).toBeTruthy();
  expect(screen.queryByText("Try again")).toBeNull();
  expect(room("page-change", "page-copy", "public-pages")).toEqual(before);
  await touch("touchEnd", 0);
});
