import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet, type TextStyle } from "react-native";
import { libItem } from "../../test/library";
import { ItemRow } from "./ItemRow";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";

const HOUR = 3_600_000;
const now = 10 * HOUR;

function setup(
  item = libItem("a1", { title: "Checkout", template: "plan", updated_at: now - 2 * HOUR }),
  extra: { sourceName?: string; selected?: boolean } = {},
) {
  const fns = { onOpen: jest.fn(), onMenu: jest.fn() };
  return { item, fns, ui: <ItemRow item={item} now={now} place={{ first: true, last: true }} {...extra} {...fns} /> };
}

beforeEach(() => textAt(1));

describe("ItemRow", () => {
  it("shows the title, what it is and when, read as one label, with no 'Working' on an open row", async () => {
    const { ui } = setup();
    await render(ui);
    const row = screen.getByRole("button", { name: "Checkout, from Claude Code, shop-web, vm0, Plan, 2 hours ago" });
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
    expect(screen.getByTestId("row-from")).toHaveTextContent("Claude Code");
    for (const said of ["Plan", "· v3", "· home"]) expect(screen.getByText(said)).toBeTruthy();
    expect(screen.getByText("Asks a question")).toHaveStyle({ color: "#4C30DB" });
    expect(screen.getByText("now")).toBeTruthy();
    expect(screen.getByTestId("row-a2").props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByRole("button", { name: /^Untitled, .*Plan version 3, .*, home, just now$/ })).toBeTruthy();
  });
  it("calls your upload by its file type, never '1 round · Working' (UP-4)", async () => {
    const files = { count: 1, ext: "docx", type: "application/octet-stream", size: 2048 };
    const { ui } = setup(libItem("a3", { title: "plan.docx", kind: "upload", author: "yours", files, updated_at: now }));
    await render(ui);
    expect(screen.getByRole("button", { name: "plan.docx, from you, DOCX, just now" })).toBeTruthy();
    expect(screen.getByText("DOCX")).toBeTruthy();
    expect(screen.getByText("· 2.0 KB")).toBeTruthy();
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
      drawn.push(JSON.stringify(view.toJSON()).match(/M4 21a8|M1\.25 20/)?.[0] ?? "");
      if (access.mode === "level") expect(screen.getByRole("button", { name: /access level, Agents allowed/ })).toBeTruthy();
      await view.unmount();
    }
    expect(drawn).toEqual(["M4 21a8", "M1.25 20", "M1.25 20"]);
  });
  it("says the page where a search found its words", async () => {
    const found = { in: "text", post: "p_2", page: "risks", page_title: "Risks" };
    await render(setup(libItem("a6", { title: "Review", template: "plan", found, updated_at: now })).ui);
    expect(screen.getByText("Found on page “Risks”")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Review, .*, Plan, Found on page “Risks”, just now$/ })).toBeTruthy();
  });
  it("says a search found its words in the agent's reply", async () => {
    await render(setup(libItem("a7", { title: "Mooring", template: "plan", found: { in: "reply" }, updated_at: now })).ui);
    expect(screen.getByText("Found in the agent’s reply")).toBeTruthy();
  });
  it("says nothing about a search when the server doesn't", async () => {
    await render(setup(libItem("a8", { title: "Older server", template: "plan", updated_at: now })).ui);
    expect(screen.getByText("Plan")).toBeTruthy();
    expect(screen.queryByText(/Found/)).toBeNull();
  });
  it("says an approval waits for your OK", async () => {
    const { ui } = setup(libItem("a4", { status: "ready", needs_you: true, updated_at: now }));
    await render(ui);
    expect(screen.getByText("Wants your OK")).toBeTruthy();
  });
  it("says a review wants your OK, not that it asks a question", async () => {
    const { ui } = setup(libItem("a5", { title: "Plan", open_questions: 1, needs_you: true, wants_ok: true, updated_at: now }));
    await render(ui);
    expect(screen.getByText("Wants your OK")).toBeTruthy();
    expect(screen.queryByText(/asks a question/)).toBeNull();
    expect(screen.getByRole("button", { name: /^Plan, .*, Claude Code wants your OK, just now$/ })).toBeTruthy();
  });
  it("shows an image an agent posted small, with its type instead of a version count", async () => {
    const files = { count: 1, ext: "png", type: "image/png", size: 120_000 };
    const { ui } = setup(libItem("a6", { title: "Walk screenshot", files, thumb_url: "https://s.example/blob/1", updated_at: now }));
    await render(ui);
    expect(screen.getByTestId("row-type")).toHaveTextContent("PNG");
    expect(screen.getByText("· 117 KB")).toBeTruthy();
    expect(screen.queryByText(/version|v1/)).toBeNull();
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
    expect(screen.getAllByText("PNG", { includeHiddenElements: true })).toHaveLength(2); // the box, and the type
  });
  it("says who can read an agent's row", async () => {
    const { ui } = setup(libItem("a7", { title: "Brief", access: { mode: "creator", grants: 0 }, updated_at: now }));
    await render(ui);
    expect(screen.getByTestId("row-see")).toHaveTextContent("Only its agent");
    expect(screen.getByRole("button", { name: /^Brief, .*, Who can see it: you, only the agent that made it, just now$/ })).toBeTruthy();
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
  it("says who can read your own row, and Public when anybody can open it", async () => {
    const own = libItem("u1", { title: "Receipts", author: "yours", kind: "upload", updated_at: now - HOUR });
    const access = { mode: "machine", machine: "vm0", grants: 2 };
    const view = await render(setup({ ...own, access } as never).ui);
    expect(screen.getByTestId("row-see")).toHaveTextContent("vm0 + 2 more");
    await view.unmount();
    const by = { agent: "claude-code", at: now - HOUR };
    await render(setup({ ...own, access, public: true, published_by: by } as never).ui);
    expect(screen.getByTestId("row-see")).toHaveTextContent("Public");
    expect(
      screen.getByRole("button", { name: /^Receipts, from you, .*you, agents on vm0 \+ 2 more, anyone with the link, 1 hour ago$/ }),
    ).toBeTruthy();
  });
  it("has the sign of people as soon as somebody can let themselves in, and no more words", async () => {
    const access = { mode: "only_you", grants: 0, title_only: false };
    const own = libItem("u3", { title: "Offer", author: "yours", kind: "canvas", canvas_version: 1, updated_at: now, access } as never);
    const drawn = async (more: object) => {
      const view = await render(setup({ ...own, ...more } as never).ui);
      const see = screen.getByTestId("row-see");
      const got = {
        sign: JSON.stringify(see.children.at(-1)),
        words: see.children.length,
        label: view.getByRole("button").props.accessibilityLabel,
      };
      await view.unmount();
      return got;
    };
    const [alone, shared, invited, linked] = [
      await drawn({}),
      await drawn({ shared_with: 1 }),
      await drawn({ invited: 1 }),
      await drawn({ links: 1 }),
    ];
    expect([invited.sign, linked.sign]).toEqual([shared.sign, shared.sign]);
    expect(alone.sign).not.toBe(shared.sign);
    expect(linked.label).toContain("Who can see it: you, 1 open link");
  });
  it("says an unpublished artifact is only yours, and nothing of Public once its page ended", async () => {
    const own = libItem("u2", { title: "Offer", author: "yours", kind: "canvas", canvas_version: 1, unpublished: true, updated_at: now });
    const access = { mode: "only_you", grants: 0, title_only: false };
    await render(setup({ ...own, access, public: true, public_until: now } as never).ui);
    expect(screen.getByRole("button", { name: /^Offer, from you, Note, Who can see it: you, just now$/ })).toBeTruthy();
    expect(screen.queryByText(/Public/)).toBeNull();
  });
  it("never cuts from whom it is or what waits, and shortens the type last", async () => {
    await render(setup(libItem("a8", { needs_you: true, wants_read: "codex", updated_at: now })).ui);
    expect(screen.getByTestId("row-wait")).toHaveTextContent("Codex asks for access");
    for (const id of ["row-wait", "row-from"]) expect(screen.getByTestId(id)).not.toHaveProp("numberOfLines");
    expect(screen.getByTestId("row-from").parent).toHaveStyle({ flexShrink: 0 });
    expect(screen.getByTestId("row-type")).toHaveProp("numberOfLines", 1);
  });
  it("shows a star beside the title and says it, except under Starred", async () => {
    const item = libItem("a9", { title: "Pick a job queue", starred: true, needs_you: true, open_questions: 1, updated_at: now });
    const { ui } = setup(item);
    const view = await render(ui);
    expect(screen.getByTestId("row-star")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Pick a job queue, starred, from Claude Code/ })).toBeTruthy();
    await view.rerender(
      <ItemRow item={item} now={now} place={{ first: true, last: true }} said="Starred" onOpen={jest.fn()} onMenu={jest.fn()} />,
    );
    expect(screen.queryByTestId("row-star")).toBeNull();
    expect(screen.getByRole("button", { name: /^Pick a job queue, from Claude Code/ })).toBeTruthy();
  });
  it("shows the whole title in large text, so that two titles never read the same", async () => {
    const view = await render(setup().ui);
    expect(screen.getByText("Checkout")).toHaveProp("numberOfLines", 2);
    await view.unmount();
    textAt(2);
    try {
      await render(setup().ui);
      expect(screen.getByText("Checkout").props.numberOfLines).toBeUndefined();
    } finally {
      textAt(1);
    }
  });
  it("lets the empty room after a short name give way before the words beside the sign", async () => {
    await render(setup(libItem("u3", { title: "Budget", author: "yours", updated_at: now })).ui);
    expect(screen.getByTestId("row-room")).toHaveStyle({ width: 70, minWidth: 10, flexShrink: 1000 });
    // `flex: 1` would count its words as no width, and the room would never give way.
    expect(screen.getByTestId("row-type").parent).toHaveStyle({ flexGrow: 1, flexShrink: 1 });
    expect(screen.getByTestId("row-type").parent).not.toHaveStyle({ flex: 1 });
    // What it is stands apart from the name also by its colour.
    const color = (id: string) => StyleSheet.flatten<TextStyle>(screen.getByTestId(id).props.style as TextStyle)?.color;
    expect(color("row-type")).not.toBe(color("row-from"));
  });
  it("lets a word beside the sign leave whole, never a piece of it", async () => {
    const own = libItem("u4", { title: "Budget", author: "yours", updated_at: now });
    await render(setup({ ...own, access: { mode: "machine", machine: "vm0", grants: 2 } } as never).ui);
    // The gap counts before the first word too, so a word as wide as its place no longer fits there and drops out.
    const words = screen.getByText("vm0 + 2 more").parent;
    expect(words).toHaveStyle({ flexWrap: "wrap", overflow: "hidden", columnGap: 5 });
    expect(words?.children).toHaveLength(3);
  });
  it("lets large text take another line for the type, so the name stays whole", async () => {
    textAt(2);
    try {
      await render(setup().ui);
      expect(screen.getByTestId("row-from")).toHaveTextContent("Claude Code");
      expect(screen.getByTestId("row-type").parent).not.toBe(screen.getByTestId("row-from").parent?.parent);
      expect(screen.queryByText("· v1")).toBeNull();
    } finally {
      textAt(1);
    }
  });
});
