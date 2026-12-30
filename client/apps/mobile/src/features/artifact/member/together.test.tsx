/** Several people in one artifact: whose words are whose, what is yours to change, and what you can send along. */
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import type { LibraryItem, ReplyView } from "@cadenza/app-transport/api";
import { unsent } from "../../../lib/unsent";
import { screenReaderProblems } from "../../../test/a11y";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { libItem } from "../../../test/library";
import { long, sharing, show, thu } from "../../../test/memberArtifact";

jest.mock("../../../../modules/cadenza-sideways", () => ({
  SidewaysArea: jest.requireActual<typeof import("react-native")>("react-native").View,
}));
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../../native/shareFile", () => ({ shareFile: jest.fn(), downloadToShare: jest.fn() }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const open = aQuestion({ id: "q1", post_id: "p1" });
const port = aQuestion({ id: "q2", post_id: "p1", text_html: "<p>Which port?</p>", status: "answered", waiting: false });
const answered = (over: Partial<ReplyView>) =>
  aView({ questions: [port], replies: [aReply({ id: "r1", kind: "answer", question: "q2", choice: "8080", text: "", ...over })] });
const byThu = { author: thu } as Partial<ReplyView>;
const byMe = { author: { id: "", handle: "me", name: "Me", server: "cz.test", you: true } } as Partial<ReplyView>;
const post = (n: number, made: object = { kind: "owner" }) =>
  ({ ...aView().posts[0]!, id: `p${n}`, seq: n, title: "", made_by: made }) as never;
/** Your own artifact, with Thu in it. */
const mine = (over: Parameters<typeof show>[0] = {}) =>
  show({
    row: libItem("t1"),
    ...over,
    answers: { sharing: () => ({ ...sharing("owner"), people: [{ person: thu, role: "edit", state: "in" }] }), ...over.answers },
  });

describe("an answer", () => {
  it("waits for an unlisted artifact's owner before naming anyone or clearing a draft", async () => {
    let finish!: () => void;
    const pending = new Promise<void>((done) => {
      finish = done;
    });
    unsent.keep("src1", "q2", { choice: "8080" });
    try {
      await show({
        listed: false,
        view: answered({ delivered: true }),
        answers: {
          sharing: async () => {
            await pending;
            return sharing("edit");
          },
        },
      });
      expect(screen.queryByText(/You answered/)).toBeNull();
      expect(screen.queryByTestId("answer-again")).toBeNull();
      expect(unsent.read("src1", "q2")).toEqual({ choice: "8080" });
      await act(async () => finish());
      expect(screen.getByText("Long answered 8080")).toBeTruthy();
      expect(screen.getByTestId("unsent-card")).toBeTruthy();
    } finally {
      await act(async () => unsent.keep("src1", "q2", {}));
    }
  });

  it("does not offer answers offline without a library row or a server version", async () => {
    await show({ listed: false, answers: { version: () => Promise.reject(new Error("offline")) } });
    expect(screen.queryByText(/You answered/)).toBeNull();
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  });

  it("tries again instead of guessing owner when sharing fails", async () => {
    let failed = true;
    await show({
      listed: false,
      view: answered({ delivered: true }),
      answers: {
        sharing: async () => {
          if (failed) throw new Error("offline");
          return sharing("edit");
        },
      },
    });
    expect(screen.queryByText(/You answered/)).toBeNull();
    expect(screen.queryByTestId("answer-again")).toBeNull();
    expect(screen.getByRole("button", { name: "Try again" }).parent).toHaveStyle({ paddingHorizontal: 14 });
    failed = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("Long answered 8080")).toBeTruthy());
  });

  it("does not call Thu's answer yours when you correct it", async () => {
    await mine({ view: answered({ ...byThu, delivered: true }) });
    await fireEvent.press(screen.getByTestId("answer-again"));
    expect(screen.getByText(/already has an answer/)).toBeTruthy();
  });

  it("says that an artifact went with the answer", async () => {
    await mine({ view: answered({ artifacts: ["plan"] }) });
    expect(screen.getByText(/8080 · 1 artifact/)).toBeTruthy();
  });

  it("says who gave it; its owner takes back another's until the agent has it, and then answers again", async () => {
    await mine({ view: answered(byThu) });
    expect(screen.getByText("Thu answered 8080")).toBeTruthy();
    expect(screen.queryByText(/You answered/)).toBeNull();
    expect(screen.getByRole("button", { name: "Take back" })).toBeTruthy();
    await screen.unmount();
    await mine({ view: answered({ ...byThu, delivered: true }) });
    expect(screen.getByTestId("answer-again")).toHaveTextContent("Answer again");
  });

  it.each([true, false])("keeps its action on the screen with large text, under the words (delivered: %s)", async (delivered) => {
    await mine({ view: answered({ ...byThu, delivered }) });
    expect(screen.getByTestId("answered-row")).toHaveStyle({ flexWrap: "wrap" });
    expect(screen.getByText("Thu answered 8080")).toHaveStyle({ minWidth: "65%" });
  });

  it("in somebody else's is the owner's when it names nobody, and only your own is yours to change", async () => {
    await show({ view: answered({ delivered: true }) });
    expect(screen.getByText("Long answered 8080")).toBeTruthy();
    expect(screen.queryByTestId("answer-again")).toBeNull();
    await screen.unmount();
    await show({ view: answered(byThu) });
    expect(screen.getByText("Thu answered 8080")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Take back" })).toBeNull();
    await screen.unmount();
    await show({ view: answered(byMe) });
    expect(screen.getByText("You answered 8080")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Change your answer" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("is told beforehand to count once, where somebody else can give it too", async () => {
    await show({ view: aView({ questions: [open] }) });
    expect(within(screen.getByTestId("ask-card")).getByText("You or Long can answer. The first answer counts.")).toBeTruthy();
    await screen.unmount();
    await mine({ view: aView({ questions: [open] }) });
    expect(screen.getByText("You or Thu can answer. The first answer counts.")).toBeTruthy();
  });
});

describe("words not sent", () => {
  it("name who answered first, and stay to copy", async () => {
    const s = await mine({ view: aView({ questions: [open] }) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    const reply = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", ...byThu });
    s.sync.getState().threads.t1 = aView({ questions: [{ ...open, status: "answered", waiting: false }], replies: [reply] });
    await s.again();
    const card = within(screen.getByTestId("unsent-card"));
    expect(card.getByText("Thu just answered. Your text is still here to copy.")).toBeTruthy();
    expect(card.getByText("Red")).toBeTruthy();
  });
});

describe("an agent that wants an OK", () => {
  const review = aQuestion({ id: "q3", post_id: "p1", review: true, choices: undefined });
  it("returns an editor's unfinished comment on opening the next version", async () => {
    unsent.keep("src1", "p1.comment", { text: "Leave this in" });
    const view = aView({ questions: [{ ...review, status: "replaced" }], posts: [post(1), post(2)] });
    await show({ view });
    const card = within(screen.getByTestId("unsent-card"));
    expect(card.getByText("Leave this in")).toBeTruthy();
    await fireEvent.press(card.getByText("Discard"));
    expect(unsent.read("src1", "p1.comment")).toEqual({});
  });

  it("says who else can give it, and leaves Dismiss to the owner", async () => {
    const view = aView({ questions: [review], posts: [post(1), post(2)] });
    await show({ view });
    await fireEvent.press(screen.getAllByRole("tab")[0]!);
    expect(screen.getByText("You or Long can answer. The first answer counts.")).toBeTruthy();
    expect(screen.getByTestId("approve").props.accessibilityState.disabled).toBe(true);
    expect(screen.queryByTestId("dismiss-review")).toBeNull();
    await screen.unmount();
    await mine({ view });
    await fireEvent.press(screen.getAllByRole("tab")[0]!);
    expect(screen.getByTestId("dismiss-review")).toBeTruthy();
  });
});

describe("versions", () => {
  it("carry the name of who made them, and go back for who can edit", async () => {
    const view = aView({ posts: [post(1), post(2, { kind: "person" })] });
    (view.posts[1] as { author?: object }).author = thu;
    const s = await show({ view, answers: { "artifact-put-back": () => ({ post_id: "p3" }) } });
    expect(screen.getByTestId("artifact-made-by")).toHaveTextContent("By Thu");
    expect(screen.getByTestId("artifact-meta").parent).toHaveTextContent(/ · By Thu$/);
    await fireEvent.press(screen.getAllByRole("tab")[0]!);
    expect(screen.getByTestId("artifact-meta").parent).toHaveTextContent(/ · By the owner$/);
    expect(screen.getByTestId("artifact-made-by").props.accessibilityLabel).toBe("By Long");
    expect(screen.getByTestId("member-line")).toHaveTextContent(/^Long's/);
    await fireEvent.press(await screen.findByTestId("put-back"));
    expect(s.client.call).toHaveBeenCalledWith("artifact-put-back", { params: { id: "t1" }, body: { version: 1, base_version: 2 } });
  });
  it("only say that a newer one is there to who can only view", async () => {
    await show({ role: "view", view: aView({ posts: [post(1), post(2)] }) });
    await fireEvent.press(screen.getAllByRole("tab")[0]!);
    expect(screen.getByTestId("older-version")).toBeTruthy();
    expect(screen.queryByTestId("put-back")).toBeNull();
  });
});

describe("a canvas", () => {
  const view = aView({ thread: { ...aView().thread, kind: "canvas" } });
  it("is written in by who can edit, and only read by who can view", async () => {
    const s = await show({ view });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    await fireEvent.press(screen.getByTestId("menu-edit-canvas"));
    expect(s.shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "canvas", source: "src1", id: "t1" } });
    await screen.unmount();
    await show({ role: "view", view });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    expect(screen.queryByTestId("menu-edit-canvas")).toBeNull();
  });
});

describe("comments", () => {
  it("say who wrote them, and where another took a correction's place, who did", async () => {
    const replies = [
      aReply({ id: "c1", text: "Too dark", artifacts: ["plan", "sketch"], ...byThu }),
      aReply({ id: "c2", text: "Fine by me" }),
      aReply({ id: "r1", kind: "answer", question: "q2", choice: "8080", text: "", delivered: true }),
      aReply({ id: "r2", kind: "answer", question: "q2", choice: "9090", text: "", correction: true, ...byThu }),
    ];
    await show({ view: aView({ questions: [port], replies }) });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    await fireEvent.press(screen.getByRole("menuitem", { name: /^Reply/ }));
    const said = screen.getAllByTestId("sent-reply");
    const of = (words: RegExp) => said.find((r) => within(r).queryAllByText(words).length)!;
    expect(of(/Too dark/)).toHaveTextContent(/Thu/);
    expect(of(/Too dark/)).toHaveTextContent(/2 artifacts/);
    expect(of(/Fine by me/)).toHaveTextContent(/Long/);
    expect(of(/Long answered 8080/)).toHaveTextContent(/Thu corrected this since/);
  });
});

describe("another artifact with an answer", () => {
  const item = (id: string, over: Partial<LibraryItem> = {}) =>
    libItem(id, { title: id, kind: "canvas", role: "view", from: long, author: "shared", ...over } as Partial<LibraryItem>);
  const library = () => ({
    items: [item("Price list"), item("Of Thu", { from: thu }), item("Mine", { role: undefined, from: undefined, author: "you" })],
  });
  const settled = () => act(() => new Promise<void>((done) => setTimeout(done, 0)));

  it("opens the artifact picker from the card without counting artifacts as files", async () => {
    await show({ view: aView({ questions: [open] }), answers: { library } });
    const card = within(screen.getByTestId("ask-card"));
    await fireEvent.press(card.getByRole("button", { name: "Attach an artifact" }));
    await fireEvent(screen.getByTestId("answer-sheet-root").parent!, "show");
    await settled();
    await fireEvent.press(screen.getByText("Price list"));
    expect(screen.getByTestId("attached-artifact")).toBeTruthy();
    expect(card.getByRole("button", { name: "Attach files" })).toBeTruthy();
  });

  it("gives the artifact icon its own tap target", async () => {
    await show({ view: aView({ questions: [open] }) });
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(screen.getByTestId("attach-artifact").children).toHaveLength(1);
    expect(screen.getByTestId("attach-artifact")).toHaveStyle({ width: 44, height: 44 });
  });

  it("keeps the kind and two lines of a title in the picker", async () => {
    await show({
      view: aView({ questions: [open] }),
      answers: { library: () => ({ items: [item("Prices"), item("Plan", { kind: "upload" })] }) },
    });
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    expect(screen.getByText("Prices").props.numberOfLines).toBe(2);
    expect(screen.getByRole("menuitem", { name: "Prices, note" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Plan, upload" })).toBeTruthy();
  });

  it("explains a picker failure and retries without showing a transport error", async () => {
    const load = jest.fn(library).mockImplementationOnce(() => {
      throw new Error("Network request failed.");
    });
    await show({ view: aView({ questions: [open] }), answers: { library: load } });
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    expect(screen.queryByText("Network request failed.")).toBeNull();
    expect(screen.getByText("Could not load notes and uploads.")).toBeTruthy();
    await fireEvent.press(screen.getByText("Try again"));
    await settled();
    expect(screen.getByText("Price list")).toBeTruthy();
  });

  it("separates the three reminders on the card behind the sheet", async () => {
    await show({ view: aView({ questions: [open] }), answers: { library } });
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    await fireEvent.press(screen.getByText("Price list"));
    const text = within(screen.getByTestId("ask-card")).getByText(/The first answer counts/);
    expect(text.props.children.split("\n\n")).toHaveLength(3);
  });

  it("is picked from its owner's, says who can read it before it is sent, and goes with it", async () => {
    const answers = { library, answer: () => ({ reply: "r9" }) };
    const s = await show({ view: aView({ questions: [open] }), answers });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("ask-note"));
    // Its words break with large text instead of leaving the sheet.
    expect(screen.getByTestId("attach-artifact")).toHaveStyle({ maxWidth: "100%" });
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    expect(screen.getByText("Notes and uploads of Long that you can open")).toBeTruthy();
    expect(screen.queryByText("Of Thu")).toBeNull();
    expect(screen.queryByText("Mine")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByText("Price list"));
    expect(screen.queryByTestId("artifact-picker")).toBeNull();
    const reads = "Every agent on that computer can read Price list from now on.";
    expect(within(screen.getByTestId("answer-sheet-scroll")).queryByTestId("artifacts-read")).toBeNull();
    const footer = within(screen.getByTestId("answer-send").parent!);
    expect(footer.getByTestId("artifacts-read")).toHaveTextContent("Every agent on that computer can read this artifact from now on.");
    // The card behind the sheet has a Send of its own.
    expect(within(screen.getByTestId("ask-card")).getByText(new RegExp(reads))).toBeTruthy();
    expect(screen.queryByTestId("answer-queue")).toBeNull();
    expect(screen.getByTestId("question-queue").props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", artifacts: ["Price list"] } });
  });

  it("can be taken off again, and is yours in your own", async () => {
    await mine({ view: aView({ questions: [open] }), answers: { library } });
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    expect(screen.queryByText("Price list")).toBeNull();
    await fireEvent.press(screen.getByText("Mine"));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Mine" }));
    expect(screen.queryByTestId("artifacts-read")).toBeNull();
  });

  it("goes with a comment too", async () => {
    const s = await show({ answers: { library, "add-reply": () => ({ reply: "r9" }) }, view: aView() });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    await fireEvent.press(screen.getByRole("menuitem", { name: /^Reply/ }));
    await fireEvent.changeText(screen.getByTestId("reply-note"), "See this");
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await settled();
    await fireEvent.press(screen.getByText("Price list"));
    expect(screen.getByTestId("artifacts-read")).toHaveTextContent("Every agent on that computer can read this artifact from now on.");
    await fireEvent.press(screen.getByRole("button", { name: "Send note" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("add-reply", {
        body: expect.objectContaining({ text: "See this", artifacts: ["Price list"] }),
      }),
    );
  });

  it("is offered on no server from before sharing", async () => {
    await show({ listed: false, features: ["questions"], view: aView({ questions: [open] }) });
    expect(screen.queryByRole("button", { name: "Attach an artifact" })).toBeNull();
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(screen.getByTestId("answer-text")).toBeTruthy();
    expect(screen.queryByTestId("attach-artifact")).toBeNull();
  });
});
