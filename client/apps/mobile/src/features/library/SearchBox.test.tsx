import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { SearchBox } from "./SearchBox";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";

function setup(value: string) {
  const fns = { onChange: jest.fn(), onGroup: jest.fn(), onOpenLink: jest.fn() };
  return { fns, ui: <SearchBox value={value} groupBy="author" {...fns} /> };
}

describe("SearchBox", () => {
  it("passes typing to onChange", async () => {
    const { fns, ui } = setup("");
    await render(ui);
    expect(screen.getByPlaceholderText("Search")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Find an artifact"), "check");
    expect(fns.onChange).toHaveBeenCalledWith("check");
    expect(screenReaderProblems()).toEqual([]);
  });
  it("stops at 256 letters, an emoji being one, but keeps a pasted link whole", async () => {
    const { fns, ui } = setup("");
    await render(ui);
    const field = screen.getByLabelText("Find an artifact");
    await fireEvent.changeText(field, "🔥".repeat(300));
    expect(fns.onChange).toHaveBeenLastCalledWith("🔥".repeat(256));
    const link = `https://home.example/a/t_1?${"x".repeat(300)}`;
    await fireEvent.changeText(field, link);
    expect(fns.onChange).toHaveBeenLastCalledWith(link);
  });
  it("grows with large text instead of cutting it", async () => {
    await render(setup("").ui);
    const field = StyleSheet.flatten(screen.getByLabelText("Find an artifact").props.style);
    expect([field.height, field.minHeight]).toEqual([undefined, 44]);
    const group = StyleSheet.flatten(screen.getByRole("button", { name: "Group by: Author" }).props.style);
    expect([group.height, group.minHeight]).toEqual([undefined, 46]);
  });
  it.each([
    [1.3, undefined, undefined],
    [2, "100%", "wrap"],
  ])("gives the search the whole line with very large text: at %s", async (scale, basis, wrap) => {
    textAt(scale);
    await render(setup("").ui);
    const box = screen.getByTestId("search-box");
    expect((StyleSheet.flatten(box.props.style) as { flexBasis?: string }).flexBasis).toBe(basis);
    // Group by goes below only on a line that wraps.
    expect((StyleSheet.flatten(box.parent?.props.style) as { flexWrap?: string }).flexWrap).toBe(wrap);
  });
  it("names the current Group by and opens it", async () => {
    const { fns, ui } = setup("");
    await render(ui);
    await fireEvent.press(screen.getByRole("button", { name: "Group by: Author" }));
    expect(fns.onGroup).toHaveBeenCalledTimes(1);
  });
  it("offers nothing for plain text, even on submit", async () => {
    const { fns, ui } = setup("check");
    await render(ui);
    expect(screen.queryByText("Open this link")).toBeNull();
    await fireEvent(screen.getByLabelText("Find an artifact"), "submitEditing");
    expect(fns.onOpenLink).not.toHaveBeenCalled();
  });
  it("offers to open a pasted link, by button or by submitting", async () => {
    const link = "https://cadenza.example/a/abc";
    const { fns, ui } = setup(link);
    await render(ui);
    await fireEvent.press(screen.getByRole("button", { name: "Open this link" }));
    await fireEvent(screen.getByLabelText("Find an artifact"), "submitEditing");
    expect(fns.onOpenLink).toHaveBeenCalledTimes(2);
    expect(fns.onOpenLink).toHaveBeenCalledWith(link);
  });
});
