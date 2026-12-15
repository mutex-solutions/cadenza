import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { EMPTY_FILTER, type FilterNames, type LibraryFilter } from "@cadenza/app-state";
import { FilterLine } from "./FilterLine";

const names: FilterNames = { source: (id) => `src ${id}`, machine: (_s, m) => `box ${m}` };

function setup(filter: LibraryFilter, counts = { needsYou: 2, starred: 1 }) {
  const fns = { onChange: jest.fn(), onOpenFilter: jest.fn() };
  return { fns, ui: <FilterLine filter={filter} {...counts} shown={3} total={12} names={names} {...fns} /> };
}

describe("FilterLine", () => {
  it("shows Needs you, ★ and Filter ▾ with no result line when nothing is filtered", async () => {
    const { ui } = setup(EMPTY_FILTER);
    await render(ui);
    expect(screen.getByRole("button", { name: "Needs you, 2" }).props.accessibilityState).toEqual({ selected: false });
    expect(screen.getByRole("button", { name: "Starred, 1" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Filter" }).props.accessibilityState).toEqual({ expanded: false });
    expect(screen.queryByText("Clear")).toBeNull();
  });
  it("hides Needs you and ★ when there are none and they are off", async () => {
    const { ui } = setup(EMPTY_FILTER, { needsYou: 0, starred: 0 });
    await render(ui);
    expect(screen.queryByRole("button", { name: /Needs you/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Starred/ })).toBeNull();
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
    expect(screen.getByText("Filter 2 ▾")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Filter, 2 set" })).toBeTruthy();
    expect(screen.getByText("3 of 12")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove box m1" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...f, where: null });
    await fireEvent.press(screen.getByRole("button", { name: "Remove From agents" }));
    expect(fns.onChange).toHaveBeenLastCalledWith({ ...f, who: "all" });
    await fireEvent.press(screen.getByRole("button", { name: "Clear" }));
    expect(fns.onChange).toHaveBeenLastCalledWith(EMPTY_FILTER);
  });
  it("names the search in the result line", async () => {
    const { ui } = setup({ ...EMPTY_FILTER, q: "check" });
    await render(ui);
    expect(screen.getByText("3 of 12 match “check”")).toBeTruthy();
  });
});
