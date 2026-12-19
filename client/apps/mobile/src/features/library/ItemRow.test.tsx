import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { ItemRow } from "./ItemRow";

const HOUR = 3_600_000;
const now = 10 * HOUR;

function setup(
  item = libItem("a1", { title: "Checkout", updated_at: now - 2 * HOUR }),
  extra: { sourceName?: string; selected?: boolean } = {},
) {
  const fns = { onOpen: jest.fn(), onMenu: jest.fn() };
  return { item, fns, ui: <ItemRow item={item} showAgent now={now} {...extra} {...fns} /> };
}

describe("ItemRow", () => {
  it("shows the title, rounds, status and when, read as one label", async () => {
    const { ui } = setup();
    await render(ui);
    const row = screen.getByRole("button", { name: "Checkout, 1 round, Working, 2 h ago" });
    expect(row.props.accessibilityHint).toBe("Long-press for more");
    expect(row.props.accessibilityState).toEqual({ selected: false });
    expect(screen.getByText("Checkout")).toBeTruthy();
    expect(screen.getByText("1 round")).toBeTruthy();
  });
  it("shows a star, the source name, Untitled and a need", async () => {
    const item = libItem("a2", { title: "", starred: true, open_questions: 1, posts: 3, updated_at: now });
    const { ui } = setup(item, { sourceName: "home", selected: true });
    await render(ui);
    expect(screen.getByText("★ Untitled")).toBeTruthy();
    expect(screen.getByText("3 rounds")).toBeTruthy();
    expect(screen.getByText("Claude Code asks a question")).toBeTruthy();
    expect(screen.getByText(" now · home")).toBeTruthy();
    expect(screen.getByTestId("row-a2").props.accessibilityState).toEqual({ selected: true });
  });
  it("says nothing about an agent working on your own upload", async () => {
    const { ui } = setup(libItem("a3", { title: "plan.docx", author: "yours", updated_at: now }));
    await render(ui);
    expect(screen.getByRole("button", { name: "plan.docx, 1 round, now" })).toBeTruthy();
    expect(screen.queryByText("Working")).toBeNull();
    expect(screen.getByText("now")).toBeTruthy();
  });
  it("opens on tap and shows its menu on long-press or the More action", async () => {
    const { item, fns, ui } = setup();
    await render(ui);
    const row = screen.getByTestId("row-a1");
    await fireEvent.press(row);
    expect(fns.onOpen).toHaveBeenCalledWith(item);
    await fireEvent(row, "longPress");
    await fireEvent(row, "accessibilityAction", { nativeEvent: { actionName: "longpress" } });
    expect(fns.onMenu).toHaveBeenCalledTimes(2);
    expect(fns.onMenu).toHaveBeenCalledWith(item);
  });
});
