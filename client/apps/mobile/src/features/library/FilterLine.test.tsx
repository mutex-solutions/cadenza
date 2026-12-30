import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { EMPTY_FILTER, type FilterNames, type LibraryFilter } from "@cadenza/app-state";
import { FilterLine } from "./FilterLine";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";

function minHeight(el: { props: { style?: unknown; hitSlop?: { top?: number; bottom?: number } } }): number {
  const raw = el.props.style;
  const style = typeof raw === "function" ? (raw as (s: { pressed: boolean }) => unknown)({ pressed: false }) : raw;
  const flat = StyleSheet.flatten(style as never) as { minHeight?: number; height?: number };
  // The visible size plus the hit slop: the area a finger can land on.
  return (flat.minHeight ?? flat.height ?? 0) + (el.props.hitSlop?.top ?? 0) + (el.props.hitSlop?.bottom ?? 0);
}

const names: FilterNames = { source: (id) => `src ${id}`, machine: (_s, m) => `box ${m}` };

function setup(filter: LibraryFilter, counts = { needsYou: 2, starred: 1 }) {
  const fns = { onChange: jest.fn(), onOpenFilter: jest.fn() };
  return { fns, ui: <FilterLine filter={filter} {...counts} shown={3} total={12} names={names} {...fns} /> };
}

describe("FilterLine", () => {
  it("shows Needs you, the star and Filter with no result line when nothing is filtered", async () => {
    const { ui } = setup(EMPTY_FILTER);
    await render(ui);
    expect(screen.getByRole("button", { name: "Needs you, 2" }).props.accessibilityState).toEqual({ selected: false });
    expect(screen.getByRole("button", { name: "Starred, 1" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Filter" }).props.accessibilityState).toEqual({ expanded: false });
    expect(screen.queryByText("Clear")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("hides Needs you and ★ when there are none and they are off", async () => {
    const { ui } = setup(EMPTY_FILTER, { needsYou: 0, starred: 0 });
    await render(ui);
    expect(screen.queryByRole("button", { name: /Needs you/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Starred/ })).toBeNull();
  });
  it("takes a tap on a chip while the keyboard is up for the search", async () => {
    textAt(1);
    await render(setup(EMPTY_FILTER).ui);
    textAt(2);
    expect(screen.getByTestId("chips").props.keyboardShouldPersistTaps).toBe("handled");
  });
  it("toggles Needs you and ★", async () => {
    const { fns, ui } = setup(EMPTY_FILTER);
    await render(ui);
    await fireEvent.press(screen.getByRole("button", { name: "Needs you, 2" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, need: true });
    await fireEvent.press(screen.getByRole("button", { name: "Starred, 1" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, star: true });
  });
  it("opens the Filter sheet", async () => {
    const { fns, ui } = setup(EMPTY_FILTER);
    await render(ui);
    await fireEvent.press(screen.getByRole("button", { name: "Filter" }));
    expect(fns.onOpenFilter).toHaveBeenCalledTimes(1);
  });
  it("while filtering, counts the set filters, says what is shown and removes or clears them", async () => {
    const f: LibraryFilter = { ...EMPTY_FILTER, need: true, who: "agents", where: { source: "s1", machine: "m1" } };
    const { fns, ui } = setup(f);
    await render(ui);
    expect(screen.getByText("Filter 2")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Filter, 2 set" })).toBeTruthy();
    expect(screen.getByText("3 of 12")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove box m1" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...f, where: null });
    await fireEvent.press(screen.getByRole("button", { name: "Remove From agents" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...f, who: "all" });
    await fireEvent.press(screen.getByRole("button", { name: "Clear" }));
    expect(fns.onChange).toHaveBeenLastCalledWith(EMPTY_FILTER);
  });
  it("gives its filter chips, tags and Clear at least 44 pt touch targets", async () => {
    const f: LibraryFilter = { ...EMPTY_FILTER, who: "agents", where: { source: "s1", machine: "m1" } };
    const { ui } = setup(f);
    await render(ui);
    for (const name of ["Needs you, 2", "Starred, 1", "Filter, 2 set", "Remove box m1", "Remove From agents", "Clear"]) {
      const height = minHeight(screen.getByRole("button", { name }));
      expect({ name, ok: height >= 44 }).toEqual({ name, ok: true });
    }
  });
  it("wraps its chips with large text, so Filter is never out of sight", async () => {
    textAt(1);
    await render(setup(EMPTY_FILTER).ui);
    expect(screen.queryByTestId("chips-wrap")).toBeNull();
    await screen.unmount();
    textAt(2);
    await render(setup(EMPTY_FILTER).ui);
    expect(StyleSheet.flatten(screen.getByTestId("chips-wrap").props.style)).toMatchObject({ flexWrap: "wrap" });
  });
  it("begins Clear where the text begins when it gets a line of its own", async () => {
    const { ui } = setup({ ...EMPTY_FILTER, agent: "codex" });
    await render(ui);
    expect(screen.getByRole("button", { name: "Remove Codex" })).toBeTruthy();
    const { padding, paddingHorizontal, paddingLeft } = StyleSheet.flatten(screen.getByRole("button", { name: "Clear" }).props.style);
    expect([padding, paddingHorizontal, paddingLeft]).toEqual([undefined, undefined, undefined]);
  });
  it("leaves room between what is filtered and the first row of the list", async () => {
    await render(setup({ ...EMPTY_FILTER, agent: "codex" }).ui);
    expect(StyleSheet.flatten(screen.getByTestId("filter-result").props.style).paddingBottom).toBeGreaterThanOrEqual(8);
  });
  it("names the search in the result line", async () => {
    const { ui } = setup({ ...EMPTY_FILTER, q: "check" });
    await render(ui);
    expect(screen.getByText("3 of 12 match “check”")).toBeTruthy();
  });
});
