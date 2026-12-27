import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { useState, type ComponentProps } from "react";
import { SafeAreaInsetsContext } from "react-native-safe-area-context";
import { AccessibilityInfo, Pressable, ScrollView } from "react-native";
import { Text } from "../../../ui/Text";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { writersOf } from "@cadenza/app-state";
import { uploadFiles, PlainError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { pickToAttach } from "../../../native/photos";
import { aQuestion, aReply, aView, fakeClient, renderInApp } from "../../../test/artifact";
import { useQuestions } from "../questions/useQuestions";
import { EditorsContext, useEditors } from "../Recipient";
import { ReplyPanel as Panel } from "./ReplyPanel";
import { unsent } from "../../../lib/unsent";

jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../../native/photos", () => ({ pickToAttach: jest.fn() }));
jest.mock("../../../native/files", () => ({ pickFiles: jest.fn(), readFiles: async (files: object[]) => files }));
jest.mock("../../../native/heldFiles", () => ({
  heldFiles: { hold: async (_: string, source: object) => source, find: () => undefined, drop: () => undefined, sweep: () => undefined },
}));

/** The panel with the questions of the version, as the artifact screen gives them. */
function ReplyPanel(props: Omit<ComponentProps<typeof Panel>, "questions">) {
  const editors = useEditors(props.view);
  const questions = useQuestions({
    ...props,
    agent: "Claude Code",
    editors,
    writers: { who: writersOf(props.view), answering: "" },
    place: {},
    setSheet: () => undefined,
    toTop: () => undefined,
    seek: () => undefined,
    screen: { topAt: { current: 0 }, pageAt: { current: 0 }, going: () => false },
  });
  return <Panel {...props} questions={questions} />;
}

const upload = jest.mocked(uploadFiles);
const pick = jest.mocked(pickToAttach);

function setup(view: ThreadView, server = "0.3.1") {
  const client = fakeClient({
    version: () => ({ server }),
    answer: () => ({ reply: "r9" }),
    dismiss: () => ({}),
    "add-reply": () => ({}),
  });
  const props = { onClose: jest.fn(), onSent: jest.fn() };
  return { client, props, ui: <ReplyPanel view={view} visible {...props} /> };
}

const photoFile = (name = "p.webp") => ({ uri: `file:///${name}`, name, type: "image/webp", size: 3, photo: true });
/** Attaches what the picker gives. */
async function attach(from = "Photos and videos", at = 0) {
  await fireEvent.press(screen.getAllByRole("button", { name: "Photos and videos" })[at]!);
  await fireEvent.press(screen.getByRole("menuitem", { name: from }));
}

const btn = (name: string) => screen.getByRole("button", { name });

beforeEach(() => {
  upload.mockReset();
  upload.mockResolvedValue([]);
  pick.mockReset();
});

describe("ReplyPanel", () => {
  it("is hidden until visible", async () => {
    await renderInApp(<ReplyPanel view={aView()} visible={false} onClose={jest.fn()} onSent={jest.fn()} />, {});
    expect(screen.queryByRole("header", { name: "Reply" })).toBeNull();
  });
  it("keeps the whole reply panel clear of the status bar and navigation area", async () => {
    const s = setup(aView());
    await renderInApp(
      <SafeAreaInsetsContext.Provider value={{ top: 38, bottom: 20, left: 0, right: 0 }}>{s.ui}</SafeAreaInsetsContext.Provider>,
      s,
    );
    expect(screen.getByTestId("reply-safe-area")).toHaveStyle({ paddingTop: 38, paddingBottom: 20 });
  });
  it("Close closes it", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    expect(screen.getByRole("header", { name: "Reply" })).toBeTruthy();
    await fireEvent.press(btn("Close"));
    expect(s.props.onClose).toHaveBeenCalledTimes(1);
  });
  it("sends a note on the latest post", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    expect(btn("Send note").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Your note"), " Ship it ");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", {
      body: { post_id: "p1", kind: "note", text: "Ship it", files: undefined, send_id: expect.any(String) },
    });
    expect(s.props.onSent).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText("Your note").props.value).toBe("");
  });
  it("answers an open review with the verdict path, through the answer call", async () => {
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const s = setup(aView({ questions: [q] }));
    await renderInApp(s.ui, s);
    expect(btn("Request changes")).toBeTruthy();
    await fireEvent.press(btn("Approve"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "approve", post_id: "p1" },
    });
    await fireEvent.press(btn("Request changes"));
    expect(btn("Send").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("What should change?"), "Use the new copy");
    await fireEvent.press(btn("Send"));
    expect(s.client.call).toHaveBeenLastCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Use the new copy", post_id: "p1" },
    });
  });
  it("names the work version the note is about, not counting a decision before it", async () => {
    const post = { seq: 1, summary_html: "", attachments: [], created_at: 1 };
    const decision = { ...post, id: "d1", seq: 2, title: "Purple sign?", question_only: true };
    const s = setup(
      aView({ posts: [{ ...post, id: "p1", title: "First draft" }, decision, { ...post, id: "p3", seq: 3, title: "Second draft" }] }),
    );
    await renderInApp(s.ui, s);
    expect(screen.getByText("About version 2: Second draft")).toBeTruthy();
  });
  it("keeps the post selected when the panel opened if a new round arrives while it is open", async () => {
    function Harness({ first, next }: { first: ThreadView; next: ThreadView }) {
      const [view, setView] = useState(first);
      return (
        <>
          <ReplyPanel view={view} visible onClose={() => undefined} onSent={() => undefined} />
          <Pressable testID="arrive" onPress={() => setView(next)}>
            <Text>Arrive</Text>
          </Pressable>
        </>
      );
    }
    const first = aView({ posts: [{ id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 }] });
    const next = aView({
      posts: [
        { id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 },
        { id: "p2", seq: 2, title: "Second round", summary_html: "", attachments: [], created_at: 2 },
      ],
    });
    const s = setup(first);
    await renderInApp(<Harness first={first} next={next} />, { client: s.client });
    expect(screen.getByText("About version 1: First draft")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("arrive"));
    expect(screen.getByText("There's a newer version. This goes with version 1, the one you were reading.")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Your note"), "For round 1");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", {
      body: expect.objectContaining({ post_id: "p1", kind: "note", text: "For round 1" }),
    });
  });
  it("disables a stale review's verdicts when a new round arrives while the panel is open", async () => {
    function Harness({ first, next }: { first: ThreadView; next: ThreadView }) {
      const [view, setView] = useState(first);
      return (
        <>
          <ReplyPanel view={view} visible onClose={() => undefined} onSent={() => undefined} />
          <Pressable testID="arrive" onPress={() => setView(next)}>
            <Text>Arrive</Text>
          </Pressable>
        </>
      );
    }
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const first = aView({
      questions: [q],
      posts: [{ id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 }],
    });
    const next = aView({
      questions: [q],
      posts: [
        { id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 },
        { id: "p2", seq: 2, title: "Second round", summary_html: "", attachments: [], created_at: 2 },
      ],
    });
    const s = setup(first);
    await renderInApp(<Harness first={first} next={next} />, { client: s.client });
    await fireEvent.press(screen.getByTestId("arrive"));
    expect(screen.getAllByText(/A newer version arrived/).length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Approve" }).props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).not.toHaveBeenCalledWith("answer", expect.anything());
  });
  it("attaches files and sends them with the note", async () => {
    const ref = { sha256: "s", size: 3, type: "image/webp", name: "p.webp" };
    pick.mockResolvedValue([photoFile()]);
    upload.mockResolvedValue([ref]);
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await attach();
    expect(pick).toHaveBeenCalledWith("library");
    expect(await screen.findByText("3 B · ready")).toBeTruthy();
    expect(btn("Send note").props.accessibilityState.disabled).toBe(false);
    await fireEvent.press(btn("Send note"));
    expect(upload).toHaveBeenCalledWith(
      s.client,
      [expect.objectContaining({ name: "p.webp" })],
      expect.objectContaining({ onPart: expect.any(Function) }),
    );
    expect(s.client.call).toHaveBeenCalledWith("add-reply", { body: expect.objectContaining({ files: [ref], text: undefined }) });
  });
  it("answers a question with photos only once it has words or a choice: the server refuses photos alone", async () => {
    pick.mockResolvedValue([photoFile()]);
    upload.mockResolvedValue([{ sha256: "s", size: 3, type: "image/webp", name: "p.webp" }]);
    const s = setup(aView({ questions: [aQuestion({ choices: undefined })] }));
    await renderInApp(s.ui, s);
    await attach();
    expect(await screen.findByText("3 B · ready")).toBeTruthy();
    expect(btn("Send answer").props.accessibilityState.disabled).toBe(true);
    expect(screen.getByText("Write a few words to go with the files.")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Your answer"), "Like this");
    expect(btn("Send answer").props.accessibilityState.disabled).toBe(false);
  });
  it("sends a note with a photo again under the same id after its answer was lost", async () => {
    pick.mockResolvedValue([photoFile()]);
    upload.mockImplementation(async () => [{ sha256: "s", size: 3, type: "image/webp", name: "p.webp" }]);
    const s = setup(aView());
    let lost = true;
    s.client.call.mockImplementation(async (name: string) => {
      if (name === "add-reply" && lost) throw new PlainError("offline");
      return {} as never;
    });
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Like this");
    await attach();
    expect(await screen.findByText("3 B · ready")).toBeTruthy();
    await fireEvent.press(btn("Send note"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    lost = false;
    await fireEvent.press(btn("Send note"));
    const ids = s.client.call.mock.calls
      .filter(([name]) => name === "add-reply")
      .map(([, req]) => (req as { body: { send_id: string } }).body.send_id);
    expect(ids).toHaveLength(2);
    expect(ids[0]).toMatch(/^s_/);
    expect(ids[1]).toBe(ids[0]);
  });
  it("leaves nothing to send when the note with its photo turns out to have arrived", async () => {
    pick.mockResolvedValue([photoFile()]);
    upload.mockImplementation(async () => [{ sha256: "s", size: 3, type: "image/webp", name: "p.webp" }]);
    const s = setup(aView());
    s.client.call.mockImplementation(async (name: string) => {
      if (name === "add-reply") throw new PlainError("offline");
      return {} as never;
    });
    let arrive: (v: ThreadView) => void = () => undefined;
    function Live() {
      const [view, setView] = useState(aView());
      arrive = setView;
      return <ReplyPanel view={view} visible {...s.props} />;
    }
    await renderInApp(<Live />, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Like this");
    await attach();
    expect(await screen.findByText("3 B · ready")).toBeTruthy();
    await fireEvent.press(btn("Send note"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    const { send_id } = (s.client.call.mock.calls.find(([name]) => name === "add-reply")![1] as { body: { send_id: string } }).body;
    // The artifact is read again and shows the note.
    await act(async () =>
      arrive(aView({ replies: [aReply({ kind: "note", post: "p1", text: "Like this", question: undefined, send_id })] })),
    );
    expect(screen.getByLabelText("Your note").props.value).toBe("");
    // What is left must not go out as a second note of the photo alone.
    await fireEvent.press(btn("Send note"));
    const sent = s.client.call.mock.calls.filter(([name]) => name === "add-reply").map(([, req]) => (req as { body: object }).body);
    expect(sent.filter((b) => (b as { send_id: string }).send_id !== send_id)).toEqual([]);
    expect(screen.queryByText("p.webp")).toBeNull();
    expect(screen.queryByText("Offline.")).toBeNull();
  });
  describe("a note", () => {
    let arrive: (v: ThreadView) => void = () => undefined;
    /** The panel with add-reply answering from here, and the bodies it got. */
    async function note(answer: () => Promise<unknown>) {
      const s = setup(aView());
      const bodies: { text?: string; send_id: string }[] = [];
      s.client.call.mockImplementation(async (name: string, req: unknown) => {
        if (name !== "add-reply") return {} as never;
        bodies.push((req as { body: { send_id: string } }).body);
        return answer();
      });
      function Live() {
        const [view, setView] = useState(aView());
        arrive = setView;
        return <ReplyPanel view={view} visible {...s.props} />;
      }
      await renderInApp(<Live />, s);
      return bodies;
    }
    const offline = () => Promise.reject(new PlainError("offline"));
    const write = (text: string) => fireEvent.changeText(screen.getByLabelText("Your note"), text);
    const written = () => screen.getByLabelText("Your note").props.value as string;
    const there = (text: string, send_id?: string) =>
      act(async () => arrive(aView({ replies: [aReply({ kind: "note", post: "p1", text, question: undefined, send_id })] })));

    it("isn't lost when its photo couldn't be uploaded, whatever arrived before", async () => {
      const bodies = await note(offline);
      await write("First");
      await fireEvent.press(btn("Send note"));
      expect(await screen.findByText("Offline.")).toBeTruthy();
      await write("Second");
      pick.mockResolvedValue([photoFile()]);
      upload.mockRejectedValue(new PlainError("upload failed"));
      await attach();
      await fireEvent.press(btn("Send note"));
      expect(await screen.findByText("Upload failed.")).toBeTruthy();
      expect(bodies).toHaveLength(1);
      await there("First", bodies[0]!.send_id);
      expect(written()).toBe("Second");
      // The same words from an older app are no proof either.
      await there("Second");
      expect(written()).toBe("Second");
      expect(screen.getByText("p.webp")).toBeTruthy();
    });

    it("with a photo added after it was lost is another comment, and stays when the first arrived", async () => {
      const bodies = await note(offline);
      await write("First");
      await fireEvent.press(btn("Send note"));
      expect(await screen.findByText("Offline.")).toBeTruthy();
      upload.mockResolvedValue([{ sha256: "s", size: 3, type: "image/webp", name: "p.webp" }]);
      pick.mockResolvedValue([photoFile()]);
      await attach();
      expect(await screen.findByText("3 B · ready")).toBeTruthy();
      await there("First", bodies[0]!.send_id);
      expect(written()).toBe("First");
      expect(screen.getByText("p.webp")).toBeTruthy();
    });

    it("thrown away and written again is a new comment", async () => {
      const bodies = await note(offline);
      for (const times of [1, 2]) {
        await write("");
        await write("First");
        await fireEvent.press(btn("Send note"));
        expect(await screen.findByText("Offline.")).toBeTruthy();
        expect(bodies).toHaveLength(times);
      }
      expect(bodies[1]!.send_id).not.toBe(bodies[0]!.send_id);
    });

    it("taken back meanwhile keeps its words and photo, to send as a new one", async () => {
      const bodies = await note(async () => ({ reply: "r1", taken_back: true }));
      upload.mockResolvedValue([{ sha256: "s", size: 3, type: "image/webp", name: "p.webp" }]);
      await write("First");
      pick.mockResolvedValue([photoFile()]);
      await attach();
      await fireEvent.press(btn("Send note"));
      expect(await screen.findByText(/You took this comment back/)).toBeTruthy();
      expect(written()).toBe("First");
      expect(screen.getByText("p.webp")).toBeTruthy();
      await fireEvent.press(btn("Send note"));
      expect(bodies).toHaveLength(2);
      expect(bodies[1]!.send_id).not.toBe(bodies[0]!.send_id);
    });

    it("leaves only once its id is on the phone", async () => {
      let disk = "";
      let storing: () => Promise<void> = async () => undefined;
      const setItemAsync = async (_: string, text: string) => {
        await storing();
        disk = text;
      };
      await unsent.load({ getItemAsync: async () => null, deleteItemAsync: async () => undefined, setItemAsync }, "src1");
      const atDispatch: string[] = [];
      const bodies = await note(async () => {
        atDispatch.push(disk);
        return { reply: "r1" };
      });
      await write("First");
      await act(() => unsent.saved("src1"));
      let release = () => undefined as void;
      const held = new Promise<void>((done) => (release = done));
      storing = () => held;
      await fireEvent.press(btn("Send note"));
      expect(bodies).toHaveLength(0);
      await act(async () => release());
      await waitFor(() => expect(atDispatch).toHaveLength(1));
      expect(atDispatch[0]).toContain(bodies[0]!.send_id);
    });
  });
  it("shows why a photo couldn't be taken", async () => {
    pick.mockRejectedValue(new PlainError("Camera access is off"));
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await attach("Take a photo or video");
    expect(pick).toHaveBeenCalledWith("camera");
    expect(await screen.findByText("Camera access is off.")).toBeTruthy();
  });
  it("answers an ordinary open question with a choice, or dismisses it", async () => {
    const s = setup(aView({ questions: [aQuestion(), aQuestion({ id: "q2", status: "answered", text_html: "Old?" })] }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("The agent is waiting for this")).toBeTruthy();
    expect(screen.queryByText("Old?")).toBeNull();
    expect(btn("Send answer").props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("radio", { name: "Blue" }));
    await fireEvent.press(btn("Send answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { choice: "Blue", text: undefined, files: undefined },
    });
    await fireEvent.press(btn("Dismiss"));
    expect(s.client.call).toHaveBeenCalledWith("dismiss", { params: { id: "q1" } });
    expect(s.props.onSent).toHaveBeenCalledTimes(2);
  });
  it("asks only the question you are at when there are many, and leaves a proposal to its card", async () => {
    const proposal = aQuestion({ id: "q3", choices: undefined, proposal_html: "<p>Do it</p>", text_html: "<p>OK?</p>" });
    const s = setup(aView({ questions: [aQuestion(), aQuestion({ id: "q2", text_html: "<p>Which size?</p>", created_at: 9e12 })] }));
    const out = await renderInApp(s.ui, s);
    expect(screen.getByText("Which colour?")).toBeTruthy();
    expect(screen.queryByText("Which size?")).toBeNull();
    await out.unmount();
    const t = setup(aView({ questions: [proposal] }));
    await renderInApp(t.ui, t);
    expect(screen.queryByRole("button", { name: "Send answer" })).toBeNull();
  });
  it("sends an answer with a photo to the agent you picked when the asker is gone", async () => {
    const codex = { session_id: "s_c0de11", agent: "codex", machine: "vm-03", by: "grant" };
    const access = { artifact_id: "t1", rule: "follow", hidden: false, readers: 1, grants: [], editors: [codex] };
    const file = { sha256: "s1", size: 3, type: "image/webp", name: "shot.webp" };
    pick.mockResolvedValue([photoFile("shot.webp")]);
    upload.mockResolvedValue([file]);
    const s = setup(
      aView({ questions: [aQuestion({ asked_by: { session_id: "s_90ne", agent: "gemini", machine: "desk", ended: true } })] }),
    );
    await renderInApp(<EditorsContext.Provider value={{ access, reload: () => undefined }}>{s.ui}</EditorsContext.Provider>, s);
    await fireEvent.press(screen.getByRole("radio", { name: "Blue" }));
    await attach();
    expect(await screen.findByText("3 B · ready")).toBeTruthy();
    expect(btn("Send answer")).toBeDisabled();
    await fireEvent.press(btn("Send to Codex on vm-03"));
    await fireEvent.press(btn("Send answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { choice: "Blue", text: undefined, files: [file], session_id: codex.session_id },
    });
  });
  it("shows a failed send", async () => {
    const s = setup(aView());
    s.client.call.mockRejectedValueOnce(new PlainError("Offline"));
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Hi");
    await fireEvent.press(btn("Send note"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(s.props.onSent).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Your note").props.value).toBe("Hi");
  });
  it("lists replies already sent with whether the agent picked them up", async () => {
    const view = aView({
      replies: [
        aReply({ id: "r1", kind: "answer", choice: "Red", question_text: "<p>Which colour?</p>", delivered: true, agent_reply: "On it" }),
        aReply({ id: "r2", kind: "verdict", verdict: "approve", text: undefined }),
      ],
    });
    const s = setup(view);
    await renderInApp(s.ui, s);
    expect(screen.getByText("Your replies")).toBeTruthy();
    expect(screen.getByText(/^You answered Red/)).toBeTruthy();
    expect(screen.getByText("Agent: On it")).toBeTruthy();
    expect(screen.getByText("Agent has it")).toBeTruthy();
    expect(screen.getByText("Approved")).toBeTruthy();
    expect(screen.getByText("Not picked up yet")).toBeTruthy();
  });
  it("points a request for changes at a part, as the card on the artifact does", async () => {
    const file = { sha256: "s", size: 3, type: "image/webp", name: "shot.webp" };
    const posts = [{ ...aView().posts[0]!, attachments: [{ index: 0, file }] }];
    const s = setup(aView({ posts, questions: [aQuestion({ review: true, choices: undefined, post_id: "p1" })] }), "0.3.2");
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Request changes"));
    await fireEvent.press(btn("shot.webp"));
    await fireEvent.changeText(screen.getByLabelText("What should change?"), "Crop it");
    await fireEvent.press(btn("Send"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Crop it", post_id: "p1", spot: { attachment: 0 } },
    });
  });
  it("says which verdict corrected which", async () => {
    const said = { kind: "answer", question: "q1", delivered: true } as const;
    const replies = [
      aReply({ ...said, id: "r1", verdict: "approve", text: undefined }),
      aReply({ ...said, id: "r2", verdict: "request_changes", text: "Not yet", correction: true }),
    ];
    const s = setup(aView({ replies }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("Agent has it · You corrected this since")).toBeTruthy();
    expect(screen.getByText("Correction · Agent has it")).toBeTruthy();
  });
  it("says when the session of a waiting correction has ended", async () => {
    const s = setup(aView({ replies: [aReply({ kind: "answer", question: "q1", correction: true, session_ended: true })] }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("Correction · Not picked up: the agent's session has ended")).toBeTruthy();
  });
  it("writes on the version on screen, and keeps an unsent note for it", async () => {
    const [p1] = aView().posts;
    const s = setup(aView({ posts: [p1!, { ...p1!, id: "p2", seq: 2, title: "Second draft" }] }));
    const panel = <ReplyPanel view={aView({ posts: [p1!, { ...p1!, id: "p2", seq: 2 }] })} postId="p1" visible {...s.props} />;
    const first = await renderInApp(panel, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Tighter");
    await first.unmount();
    await renderInApp(panel, s);
    expect(screen.getByLabelText("Your note").props.value).toBe("Tighter");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", { body: expect.objectContaining({ post_id: "p1", text: "Tighter" }) });
  });
  it("has no reply form before the first post", async () => {
    const s = setup(aView({ posts: [] }));
    await renderInApp(s.ui, s);
    expect(screen.queryByLabelText("Your note")).toBeNull();
    expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
  });
  it("opens at the reply whose pin was tapped, until you touch the sheet", async () => {
    const focus = jest.spyOn(AccessibilityInfo, "sendAccessibilityEvent").mockImplementation(() => undefined);
    const reader = jest.spyOn(AccessibilityInfo, "isScreenReaderEnabled").mockResolvedValue(true);
    const scrollTo = jest.spyOn(ScrollView.prototype, "scrollTo").mockImplementation(() => undefined);
    const spot = { attachment: 0 };
    const view = aView({ replies: [aReply({ id: "r1", kind: "comment", spot }), aReply({ id: "r2", kind: "comment", spot })] });
    const s = setup(view);
    await renderInApp(<ReplyPanel view={view} visible at="r2" {...s.props} />, s);
    const laidOut = (id: string, y: number) =>
      fireEvent(screen.getByTestId(`reply-${id}`), "layout", { nativeEvent: { layout: { x: 0, y, width: 300, height: 90 } } });
    await laidOut("r1", 500);
    expect(scrollTo).not.toHaveBeenCalled();
    await laidOut("r2", 640);
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 626, animated: false });
    expect(focus).toHaveBeenCalledTimes(1);
    await fireEvent(screen.getByTestId("reply-scroll"), "touchStart");
    await laidOut("r2", 700);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    for (const spy of [focus, reader, scrollTo]) spy.mockRestore();
  });
});
