import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { ItemRow } from "./ItemRow";
import { screenReaderProblems } from "../../test/a11y";

const HOUR = 3_600_000;
const now = 10 * HOUR;

function setup(
  item = libItem("a1", { title: "Checkout", updated_at: now - 2 * HOUR }),
  extra: { sourceName?: string; selected?: boolean } = {},
) {
  const fns = { onOpen: jest.fn(), onMenu: jest.fn() };
  return { item, fns, ui: <ItemRow item={item} showAgent now={now} place={{ first: true, last: true }} {...extra} {...fns} /> };
}

describe("ItemRow", () => {
  it("shows the title, what it is and when, read as one label, with no 'Working' on an open row", async () => {
    const { ui } = setup();
    await render(ui);
    const row = screen.getByRole("button", { name: "Checkout, 1 version, 2 h ago" });
    expect(row.props.accessibilityHint).toBe("Long-press for more");
    expect(row.props.accessibilityState).toEqual({ selected: false });
    expect(screen.getByText("Checkout")).toBeTruthy();
    expect(screen.getByText("1 version")).toBeTruthy();
    expect(screen.getByText("2h")).toBeTruthy();
    expect(screen.queryByText("Working")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows the source name, Untitled and a need in the accent", async () => {
    const item = libItem("a2", { title: "", starred: true, open_questions: 1, posts: 3, updated_at: now });
    const { ui } = setup(item, { sourceName: "home", selected: true });
    await render(ui);
    expect(screen.getByText("Untitled")).toBeTruthy();
    expect(screen.getByText("3 versions · home").props.numberOfLines).toBeUndefined();
    expect(screen.getByText("Claude Code asks a question")).toHaveStyle({ color: "#4C30DB" });
    expect(screen.getByText("now")).toBeTruthy();
    expect(screen.getByTestId("row-a2").props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByRole("button", { name: /^Untitled, .*, home$/ })).toBeTruthy();
  });
  it("calls your upload by its file type, never '1 round · Working' (UP-4)", async () => {
    const { ui } = setup(libItem("a3", { title: "plan.docx", kind: "upload", author: "yours", updated_at: now }));
    await render(ui);
    expect(screen.getByRole("button", { name: "plan.docx, DOCX, now" })).toBeTruthy();
    expect(screen.getAllByText("DOCX").length).toBeGreaterThan(0);
    expect(screen.queryByText(/round|Working/)).toBeNull();
  });
  it("says an approval waits for your OK", async () => {
    const { ui } = setup(libItem("a4", { status: "ready", needs_you: true, updated_at: now }));
    await render(ui);
    expect(screen.getByText("Claude Code wants your OK")).toBeTruthy();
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
  it("says who can read your own row, shows the globe when public, and who published it", async () => {
    const own = libItem("u1", { title: "Receipts", kind: "upload", updated_at: now - HOUR });
    const { ui } = setup(Object.assign(own, { access: { mode: "machine", machine: "vm0", grants: 2 }, public: true }));
    await render(ui);
    expect(screen.getByText("Agents on vm0 + 2 more")).toBeTruthy();
    expect(screen.getByTestId("row-public")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Receipts, .*, Agents on vm0 \+ 2 more, public$/ })).toBeTruthy();
    const pub = libItem("a2", { title: "Plan", updated_at: now - HOUR });
    await render(setup(Object.assign(pub, { public: true, published_by: { agent: "claude-code", at: now - HOUR } })).ui);
    expect(screen.getByText(/Published by Claude Code/)).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Plan, .*, published by Claude Code$/ })).toBeTruthy();
  });
});
