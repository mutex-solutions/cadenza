import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { ItemRow } from "./ItemRow";
import { screenReaderProblems } from "../../test/a11y";

const HOUR = 3_600_000;
const now = 10 * HOUR;

function setup(
  item = libItem("a1", { title: "Checkout", template: "plan", updated_at: now - 2 * HOUR }),
  extra: { sourceName?: string; selected?: boolean } = {},
) {
  const fns = { onOpen: jest.fn(), onMenu: jest.fn() };
  return { item, fns, ui: <ItemRow item={item} now={now} place={{ first: true, last: true }} {...extra} {...fns} /> };
}

describe("ItemRow", () => {
  it("shows the title, what it is and when, read as one label, with no 'Working' on an open row", async () => {
    const { ui } = setup();
    await render(ui);
    const row = screen.getByRole("button", { name: "Checkout, Plan, 2 h ago" });
    expect(row.props.accessibilityHint).toBe("Long-press for more");
    expect(row.props.accessibilityState).toEqual({ selected: false });
    expect(screen.getByText("Checkout")).toBeTruthy();
    expect(screen.getByText("Plan")).toBeTruthy();
    expect(screen.getByText("2h")).toBeTruthy();
    expect(screen.queryByText("Working")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows the source name, Untitled and a need in the accent", async () => {
    const item = libItem("a2", { title: "", starred: true, open_questions: 1, posts: 3, template: "plan", updated_at: now });
    const { ui } = setup(item, { sourceName: "home", selected: true });
    await render(ui);
    expect(screen.getByText("Untitled")).toBeTruthy();
    expect(screen.getByText("Plan · version 3 · home").props.numberOfLines).toBeUndefined();
    expect(screen.getByText("Claude Code asks a question")).toHaveStyle({ color: "#4C30DB" });
    expect(screen.getByText("now")).toBeTruthy();
    expect(screen.getByTestId("row-a2").props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByRole("button", { name: /^Untitled, .*, home$/ })).toBeTruthy();
  });
  it("calls your upload by its file type, never '1 round · Working' (UP-4)", async () => {
    const files = { count: 1, ext: "docx", type: "application/octet-stream", size: 2048 };
    const { ui } = setup(libItem("a3", { title: "plan.docx", kind: "upload", author: "yours", files, updated_at: now }));
    await render(ui);
    expect(screen.getByRole("button", { name: "plan.docx, DOCX · 2.0 KB, now" })).toBeTruthy();
    expect(screen.getByText("DOCX · 2.0 KB")).toBeTruthy();
    expect(screen.queryByText(/round|Working/)).toBeNull();
  });
  it("shows a person for only you and another sign once agents are allowed, and says so where the words don't", async () => {
    const drawn: string[] = [];
    for (const access of [
      { mode: "only_you", grants: 0, title_only: false },
      { mode: "only_you", grants: 0, title_only: true },
      { mode: "level", grants: 0 },
    ]) {
      const { ui } = setup(libItem("a4", { title: "Note", author: "yours", kind: "canvas", canvas_version: 1, access } as never));
      const view = await render(ui);
      drawn.push(JSON.stringify(view.toJSON()).match(/M4 21a8|M1\.5 20a5/)?.[0] ?? "");
      if (access.mode === "level") expect(screen.getByRole("button", { name: /Access level, Agents allowed/ })).toBeTruthy();
      await view.unmount();
    }
    expect(drawn).toEqual(["M4 21a8", "M1.5 20a5", "M1.5 20a5"]);
  });
  it("says the page where a search found its words", async () => {
    const found = { in: "text", post: "p_2", page: "risks", page_title: "Risks" };
    await render(setup(libItem("a6", { title: "Review", template: "plan", found, updated_at: now })).ui);
    expect(screen.getByText("Found on page “Risks” · Plan")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Review, Found on page “Risks” · Plan, now" })).toBeTruthy();
  });
  it("says a search found its words in the agent's reply", async () => {
    await render(setup(libItem("a7", { title: "Mooring", template: "plan", found: { in: "reply" }, updated_at: now })).ui);
    expect(screen.getByText("Found in the agent’s reply · Plan")).toBeTruthy();
  });
  it("says nothing about a search when the server doesn't", async () => {
    await render(setup(libItem("a8", { title: "Older server", template: "plan", updated_at: now })).ui);
    expect(screen.getByText("Plan")).toBeTruthy();
    expect(screen.queryByText(/Found/)).toBeNull();
  });
  it("says an approval waits for your OK", async () => {
    const { ui } = setup(libItem("a4", { status: "ready", needs_you: true, updated_at: now }));
    await render(ui);
    expect(screen.getByText("Claude Code wants your OK")).toBeTruthy();
  });
  it("says a review wants your OK, not that it asks a question", async () => {
    const { ui } = setup(libItem("a5", { title: "Plan", open_questions: 1, needs_you: true, wants_ok: true, updated_at: now }));
    await render(ui);
    expect(screen.getByText("Claude Code wants your OK")).toBeTruthy();
    expect(screen.queryByText(/asks a question/)).toBeNull();
    expect(screen.getByRole("button", { name: "Plan, Claude Code wants your OK, now" })).toBeTruthy();
  });
  it("shows an image an agent posted small, with its type instead of a version count", async () => {
    const files = { count: 1, ext: "png", type: "image/png", size: 120_000 };
    const { ui } = setup(libItem("a6", { title: "Walk screenshot", files, thumb_url: "https://s.example/blob/1", updated_at: now }));
    await render(ui);
    expect(screen.getByText("PNG · 117 KB")).toBeTruthy();
    expect(screen.queryByText(/version/)).toBeNull();
    expect(screen.getByTestId("row-thumb-image", { includeHiddenElements: true }).props.source).toEqual({
      uri: "https://s.example/blob/1",
    });
  });
  it("shows the file's type when the picture can't load", async () => {
    const files = { count: 1, ext: "png", type: "image/png", size: 120_000 };
    const { ui } = setup(libItem("a6", { title: "Walk screenshot", files, thumb_url: "https://s.example/blob/1", updated_at: now }));
    await render(ui);
    await fireEvent(screen.getByTestId("row-thumb-image", { includeHiddenElements: true }), "error");
    expect(screen.queryByTestId("row-thumb-image", { includeHiddenElements: true })).toBeNull();
    expect(screen.getByText("PNG", { includeHiddenElements: true })).toBeTruthy();
  });
  it("says who can read an agent's row", async () => {
    const { ui } = setup(libItem("a7", { title: "Brief", access: { mode: "creator", grants: 0 }, updated_at: now }));
    await render(ui);
    expect(screen.getByTestId("row-access")).toBeTruthy();
    expect(screen.getByText("Only the agent that made it")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Brief, now, Only the agent that made it" })).toBeTruthy();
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
  it("says an unpublished artifact is hidden from agents, and shows no globe once its page ended", async () => {
    const own = libItem("u2", { title: "Offer", kind: "canvas", canvas_version: 1, unpublished: true, updated_at: now });
    await render(setup({ ...own, access: { mode: "only_you", grants: 0, title_only: false }, public: true, public_until: now }).ui);
    expect(screen.getByText("Hidden from agents")).toBeTruthy();
    expect(screen.queryByTestId("row-public")).toBeNull();
    expect(screen.getByRole("button", { name: /^Offer, .*, Hidden from agents$/ })).toBeTruthy();
  });
  it("never cuts what waits for you, who can read it or who published it: large text wraps", async () => {
    await render(setup(libItem("a8", { needs_you: true, wants_read: "codex", updated_at: now })).ui);
    expect(screen.getByText("Codex asks for access").props.numberOfLines).toBeUndefined();
    await render(setup(Object.assign(libItem("a9", { updated_at: now }), { access: { mode: "machine", machine: "vm0", grants: 2 } })).ui);
    expect(screen.getByText("Agents on vm0 + 2 more").props.numberOfLines).toBeUndefined();
    await render(setup(Object.assign(libItem("a10"), { public: true, published_by: { agent: "codex", at: now } })).ui);
    expect(screen.getByText(/^Published by Codex/).props.numberOfLines).toBeUndefined();
  });
});
