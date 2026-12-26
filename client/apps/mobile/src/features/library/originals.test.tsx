/** Artifacts somebody else opened to you, in the library: their rows, the menu, Leave and the invitations. */
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { EMPTY_FILTER, heardFeatures } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { LibraryItem, SharedItem } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { fakeClient } from "../../test/source";
import { textAt } from "../../test/textSize";
import { LibraryScreen } from "./LibraryScreen";

beforeEach(() => textAt(1));

const long = { id: "o_long", handle: "long", name: "Long", server: "home.example" };
const theirs = (x: Partial<LibraryItem> = {}) =>
  libItem("t9", {
    title: "Pricing",
    machine: "",
    machine_id: undefined,
    session_id: undefined,
    author: "shared",
    role: "edit",
    from: long,
    groups: { client: "shared", author: "shared" },
    ...x,
  });
const given = (x: Partial<SharedItem> = {}): SharedItem => ({
  id: "t9",
  what: "original",
  role: "edit",
  from: long,
  state: "request",
  kind: "canvas",
  created_at: 0,
  updated_at: 0,
  ...x,
});

async function open(
  o: { rows?: LibraryItem[]; items?: SharedItem[]; features?: string[]; answers?: Record<string, unknown>; shared?: boolean } = {},
) {
  const { rows = [], items = [], features = ["give", "remove-received", "share"] } = o;
  const library = fakeLibrary({ libs: [sourceLib("home", rows)], filter: { ...EMPTY_FILTER, who: o.shared ? "shared" : "all" } });
  const fake = fakeClient({
    version: () => ({ version: "1", features }),
    shared: () => ({ items }),
    people: { handle: "thu", people_field: "known" },
    ...o.answers,
  });
  heardFeatures(fake.client, features);
  const refreshThread = jest.fn(async (_: string) => undefined);
  const { Wrapper, toast } = shellWith(library, undefined, { home: { signedIn: true, client: fake.client, sync: { refreshThread } } });
  const onOpen = jest.fn();
  await render(
    <LibraryScreen onOpen={onOpen} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={{ copyLink: jest.fn(), access: jest.fn() }} />,
    { wrapper: Wrapper },
  );
  await act(async () => undefined);
  return { ...fake, library, toast, onOpen, refreshThread };
}
const menuNames = () => screen.getAllByRole("menuitem").map((m) => m.props.accessibilityLabel as string);

describe("somebody else's artifact in the library", () => {
  it("says whose it is and what you may do, and opens like your own", async () => {
    const s = await open({ rows: [theirs()] });
    expect(screen.getByTestId("row-given")).toHaveTextContent("From Long");
    expect(screen.getByText("· can edit")).toBeTruthy();
    expect(screen.getByTestId("row-t9")).toHaveProp("accessibilityLabel", expect.stringMatching(/^Pricing, .*From Long · can edit/));
    await fireEvent.press(screen.getByTestId("row-t9"));
    expect(s.onOpen).toHaveBeenCalledWith("home", "t9", undefined);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says nothing waits for you where you can only view", async () => {
    await open({ rows: [theirs({ role: "view", open_questions: 1, needs_you: false })] });
    expect(screen.getByText("· can view")).toBeTruthy();
    expect(screen.queryByText(/asks a question/)).toBeNull();
    expect(screen.getByTestId("row-t9")).toHaveProp("accessibilityLabel", expect.not.stringContaining("asks a question"));
  });

  it("says that a question waits where you can edit", async () => {
    await open({ rows: [theirs({ open_questions: 1, needs_you: true })] });
    expect(screen.getByText(/asks a question/)).toBeTruthy();
  });

  it("shortens only a long name: what you may do and the time stay whole", async () => {
    await open({ rows: [theirs({ from: { ...long, name: "Nguyễn Thị Minh Khai Phương" } })] });
    expect(screen.getByTestId("row-given")).toHaveProp("numberOfLines", 1);
    expect(screen.getByTestId("row-given")).toHaveStyle({ flexShrink: 1 });
    expect(screen.getByText("· can edit")).toHaveStyle({ flexShrink: 0 });
  });

  it("counts the public pages in the heading, as in the filter's line", async () => {
    const page = given({ id: "p1", what: "page", state: "accepted", title: "Menu", link: "https://home.example/p/1" });
    await open({ rows: [theirs()], items: [page], shared: true });
    expect(await screen.findByTestId("shared-page-p1")).toBeTruthy();
    expect(screen.getByText("2")).toBeTruthy();
    expect(screen.getByText("2 of 2")).toBeTruthy();
  });

  it("offers Star and Leave, and nothing that only its owner does", async () => {
    const s = await open({ rows: [theirs()] });
    await fireEvent(screen.getByTestId("row-t9"), "longPress");
    expect(menuNames()).toEqual(["Star, Keep it at the top", "Leave, You can't open it any more"]);
    await fireEvent.press(screen.getByRole("menuitem", { name: /^Star/ }));
    expect(s.library.star).toHaveBeenCalledWith("home", "t9", true);
  });

  it("asks before Leave, then takes it out of the library and off the phone", async () => {
    const s = await open({ rows: [theirs()], answers: { "shared-leave": () => ({}) } });
    await fireEvent(screen.getByTestId("row-t9"), "longPress");
    await fireEvent.press(screen.getByTestId("row-leave"));
    expect(screen.getByRole("header", { name: "Leave?" })).toBeTruthy();
    // A heading shows two lines at most, so the whole title stands in the message.
    const asked = screen.getByText(/^“Pricing”\s+You can't open it any more\. Long sees that you left\. What you wrote in it stays\.$/);
    expect(asked).not.toHaveProp("numberOfLines");
    expect(s.call).not.toHaveBeenCalledWith("shared-leave", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() => expect(s.toast).toHaveBeenCalledWith("You left “Pricing”"));
    expect(s.call).toHaveBeenCalledWith("shared-leave", { params: { id: "t9" } });
    expect(s.library.removed).toHaveBeenCalledWith("home", "t9");
    expect(s.refreshThread).toHaveBeenCalledWith("t9");
    expect(screen.queryByTestId("confirm-sheet")).toBeNull();
  });

  it("stays, and says why, when Leave fails", async () => {
    const no = new ApiError("internal", "Broken", 500);
    const s = await open({ rows: [theirs()], answers: { "shared-leave": () => Promise.reject(no) } });
    await fireEvent(screen.getByTestId("row-t9"), "longPress");
    await fireEvent.press(screen.getByTestId("row-leave"));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(await screen.findByText(/Broken/)).toBeTruthy();
    expect(s.library.removed).not.toHaveBeenCalled();
  });

  it("tells a copy from an artifact itself, where the server has both", async () => {
    const copy = libItem("c1", { title: "Trip", author: "shared", shared_url: "https://home.example/s/c1" });
    const items = [given({ id: "c1", what: "copy", state: "accepted", version: 1 }), given({ state: "accepted" })];
    await open({ rows: [copy, theirs()], items });
    expect(await screen.findByText("Copy from Long")).toBeTruthy();
    expect(screen.getByText("· version 1")).toBeTruthy();
    // Both say it in the same place and shape.
    expect(screen.getAllByTestId("row-given").map((n) => n.props.children)).toEqual(
      expect.arrayContaining(["Copy from Long", "From Long"]),
    );
    expect(screen.getAllByText("· can edit")).toHaveLength(1);
  });

  it("says From, as before, on a server without them", async () => {
    const copy = libItem("c1", { title: "Trip", author: "shared", shared_url: "https://home.example/s/c1" });
    await open({ rows: [copy], items: [given({ id: "c1", what: undefined, state: "accepted", version: 1 })], features: ["give"] });
    expect(await screen.findByText(/^From Long/)).toBeTruthy();
    expect(screen.queryByText(/Copy from/)).toBeNull();
  });
});

describe("an invitation to an artifact itself", () => {
  const invited = async (answers: Record<string, unknown> = {}) => {
    const s = await open({
      items: [given()],
      answers: { "shared-decide": () => given({ title: "Pricing", state: "accepted" }), ...answers },
    });
    await fireEvent.press(await screen.findByRole("button", { name: /^Long wants to share a note/ }));
    return s;
  };

  it("says what you may do before you accept, and offers no title", async () => {
    await invited();
    expect(
      screen.getByText("You can edit it. You will see everything in it, also older versions. Everybody who has it sees your name."),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show title" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has no Undo after Accept: Leave is the way out", async () => {
    const s = await invited();
    const answers = screen
      .getAllByRole("button")
      .map((b) => b.props.accessibilityLabel)
      .filter((name) => name === "Accept" || name === "Decline");
    expect(answers).toEqual(["Accept", "Decline"]);
    await fireEvent.press(screen.getByRole("button", { name: "Accept" }));
    await waitFor(() => expect(s.toast).toHaveBeenCalledWith(expect.any(String), undefined));
    expect(s.call).toHaveBeenCalledWith("shared-decide", { params: { id: "t9" }, body: expect.objectContaining({ decision: "once" }) });
    expect(s.library.returned).toHaveBeenCalledWith("home", "t9");
  });

  it("has an Undo after Decline", async () => {
    const s = await invited({ "shared-undo": () => ({}) });
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(s.toast).toHaveBeenCalledWith(expect.any(String), expect.any(Function)));
  });

  it("is answered once by a double tap", async () => {
    let answer = (_: unknown) => {};
    const s = await invited({ "shared-decide": () => new Promise((r) => (answer = r)) });
    const decline = screen.getByRole("button", { name: "Decline" });
    // Both before the screen draws again.
    await act(async () => {
      decline.props.onClick?.({ nativeEvent: {}, stopPropagation: () => undefined });
      decline.props.onClick?.({ nativeEvent: {}, stopPropagation: () => undefined });
    });
    expect(s.call.mock.calls.filter(([name]) => name === "shared-decide")).toHaveLength(1);
    await act(async () => answer(given({ state: "declined" })));
    expect(s.library.returned).not.toHaveBeenCalled();
  });

  it("says what a block closes before it blocks", async () => {
    const s = await invited();
    await fireEvent.press(screen.getByRole("button", { name: /^Block/ }));
    // The heading has room for two lines: who it is stands whole in the message.
    expect(screen.getByText(/^Long \(@long\)\s+Everything they shared with you closes/)).toBeTruthy();
    expect(s.call).not.toHaveBeenCalledWith("shared-decide", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-cancel"));
    expect(screen.queryByText(/Everything they shared with you closes/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: /^Block/ }));
    expect(screen.getByRole("header", { name: "Block and report?" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() =>
      expect(s.call).toHaveBeenCalledWith("shared-decide", { params: { id: "t9" }, body: expect.objectContaining({ decision: "block" }) }),
    );
  });
});
