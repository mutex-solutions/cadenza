// Files attached on the phone: every state of the row, in each place words are written, and what is sent.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import { ApiError, uploadFiles, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { commentsOf, keepComment, wordsKey } from "@cadenza/app-state";
import { unsent } from "../../../lib/unsent";
import { pickFiles } from "../../../native/files";
import { heldFiles } from "../../../native/heldFiles";
import { pickToAttach } from "../../../native/photos";
import { screenReaderProblems } from "../../../test/a11y";
import { aQuestion, aReply, aView, fakeClient, renderInApp } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";
import { CommentSheet } from "../CommentSheet";
import { ChangeComment } from "../questions/ChangeComment";
import { ReviewCard } from "../ReviewCard";

jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../../native/photos", () => ({ pickToAttach: jest.fn() }));
jest.mock("../../../native/files", () => ({ pickFiles: jest.fn(), readFiles: async (files: object[]) => files }));
jest.mock("../../../native/heldFiles", () => ({ heldFiles: { hold: jest.fn(), find: jest.fn(), drop: jest.fn() } }));

type Picked = Awaited<ReturnType<typeof pickFiles>>[number];
const a = (name: string, over: Partial<Picked> = {}): Picked => ({
  uri: `file:///picked/${name}`,
  name,
  type: "application/pdf",
  size: 4,
  ...over,
});
const photo = a("shot.webp", { type: "image/webp", photo: true });
const refOf = (name: string): FileRef => ({ sha256: `sha-${name}`, name, size: 4, type: "application/pdf" });
const offline = () => new ApiError("offline", "Can't reach the server.", 0);

const upload = jest.mocked(uploadFiles);
const goesUp = () => upload.mockImplementation(async (_, items) => items.map((i) => refOf(i.name)));
beforeEach(() => {
  for (const f of [upload, pickFiles, pickToAttach, heldFiles.hold, heldFiles.find, heldFiles.drop]) jest.mocked(f).mockReset();
  jest.mocked(heldFiles.hold).mockImplementation(async (_, source, file) => ({ ...source, uri: `file:///held/${file.id}` }));
  goesUp();
});
afterEach(() => unsent.forget("src1"));

const button = (name: string | RegExp) => {
  const sheet = screen.queryByTestId("answer-sheet");
  return (sheet ? within(sheet) : screen).getByRole("button", { name });
};
const off = (id: string) => screen.getByTestId(id).props.accessibilityState.disabled as boolean;
async function attach(from: "Take a photo or video" | "Photos and videos" | "Files", ...files: Picked[]) {
  if (from === "Files") jest.mocked(pickFiles).mockResolvedValueOnce(files);
  else jest.mocked(pickToAttach).mockResolvedValueOnce(files);
  if (from === "Files") return fireEvent.press(button(/^Attach files/));
  await fireEvent.press(button("Photos and videos"));
  await fireEvent.press(screen.getByRole("menuitem", { name: from }));
}
const asking = (...ids: string[]) =>
  aView({ questions: ids.map((id) => aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>` })) });
/** The sheet to write an answer in, with a choice picked. */
async function answering(handlers = {}, features?: string[]) {
  const s = await openArtifact(asking("a"), handlers, features);
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  await fireEvent.press(screen.getByTestId("ask-note"));
  return s;
}

describe("files with an answer", () => {
  it("opens the library from the card without picking a document", async () => {
    await openArtifact(asking("a"));
    jest.mocked(pickToAttach).mockResolvedValueOnce([photo]);
    await fireEvent.press(button("Photos and videos"));
    await fireEvent(screen.getByTestId("answer-sheet-root").parent!, "show");
    expect(pickToAttach).toHaveBeenCalledWith("library");
    expect(pickFiles).not.toHaveBeenCalled();
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
  });

  it("opens Files from the card and counts only this answer's files after reopening", async () => {
    await openArtifact(asking("a", "b"));
    jest.mocked(pickFiles).mockResolvedValueOnce([a("one.pdf"), a("two.pdf")]);
    await fireEvent.press(button("Attach files"));
    await fireEvent(screen.getByTestId("answer-sheet-root").parent!, "show");
    expect(pickFiles).toHaveBeenCalledTimes(1);
    expect(await screen.findAllByText("4 B · ready")).toHaveLength(2);
    expect(unsent.read("src1", "b").files).toBeUndefined();
    await fireEvent.press(within(screen.getByTestId("answer-sheet")).getByRole("button", { name: "Close" }));
    expect(button("Attach files, 2 attached")).toHaveTextContent("2");
    await fireEvent.press(screen.getByTestId("ask-note"));
    await attach("Files");
    expect(button("Attach files, 2 attached")).toBeTruthy();
    await fireEvent.press(button("Remove one.pdf"));
    expect(button("Attach files, 1 attached")).toHaveTextContent("1");
    await fireEvent.press(button("Remove two.pdf"));
    expect(button("Attach files")).toBeTruthy();
  });

  it("come from the camera, the library or Files, and are sent with it", async () => {
    const s = await answering();
    await fireEvent.press(button("Photos and videos"));
    expect(screen.getByText("Pictures up to 25 MB, MP4 videos up to 500 MB, other files up to 25 MB.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(within(screen.getByTestId("attach-sheet")).getByRole("button", { name: "Close" }));
    await attach("Take a photo or video", photo);
    expect(pickToAttach).toHaveBeenLastCalledWith("camera");
    // The sheet is gone again once the camera is.
    expect(screen.queryByTestId("attach-sheet")).toBeNull();
    await attach("Photos and videos", a("walk.mov", { type: "application/octet-stream" }));
    expect(pickToAttach).toHaveBeenLastCalledWith("library");
    await attach("Files", a("plan.pdf"));
    expect(await screen.findAllByText("4 B · ready")).toHaveLength(3);
    expect(screen.getByText(/Videos keep the place and time/)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect(s.sent("answer")).toEqual([
      { params: { id: "a" }, body: { choice: "Red", files: ["shot.webp", "walk.mov", "plan.pdf"].map(refOf) } },
    ]);
    expect(unsent.read("src1", "a")).toEqual({});
    expect(heldFiles.drop).toHaveBeenCalledTimes(3);
  });

  it("hold Send and Add to queue while they go up, in the sheet and on the card", async () => {
    let done: (refs: FileRef[]) => void = () => undefined;
    let part: (n: number) => void = () => undefined;
    upload.mockImplementation((_, __, how) => {
      part = how!.onPart!;
      return new Promise((r) => (done = r));
    });
    await answering();
    await attach("Files", a("plan.pdf"));
    await act(async () => part(0.62));
    expect(screen.getByText("4 B · 62%")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Uploading plan.pdf" }).props.accessibilityValue).toEqual({ min: 0, max: 100, now: 62 });
    expect(screen.getByText("1 file still uploading")).toBeTruthy();
    expect([off("answer-send"), off("answer-queue")]).toEqual([true, true]);
    // Closed, it goes on.
    await fireEvent.press(within(screen.getByTestId("answer-sheet")).getByRole("button", { name: "Close" }));
    expect([off("send-answer"), off("question-queue")]).toEqual([true, true]);
    await act(async () => done([refOf("plan.pdf")]));
    expect([off("send-answer"), off("question-queue")]).toEqual([false, false]);
  });

  it("are no answer by themselves: a few words or a choice go with them", async () => {
    await openArtifact(asking("a"));
    await fireEvent.press(screen.getByTestId("ask-note"));
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    expect(screen.getByText("Write a few words to go with the files.")).toBeTruthy();
    expect(screen.queryByTestId("answer-send")).toBeNull();
    await fireEvent.changeText(screen.getByTestId("answer-text"), "See the plan");
    expect(off("answer-send")).toBe(false);
  });

  it("that failed say why, and go up again when asked", async () => {
    upload.mockRejectedValueOnce(new PlainError("The disk is full"));
    await answering();
    await attach("Files", a("plan.pdf"));
    expect(await screen.findByText("The disk is full.")).toBeTruthy();
    expect(screen.getByText("Not uploaded")).toBeTruthy();
    await fireEvent.press(button("Try again: plan.pdf"));
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
  });

  it("go up by themselves once the connection is back, while the answer waits for Send, and only their line goes", async () => {
    upload.mockRejectedValue(offline());
    const s = await answering();
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · waiting");
    await fireEvent.press(screen.getByTestId("answer-send"));
    await screen.findAllByText(/Nothing was sent\. Your words are kept here\./);
    expect(screen.getByText("1 file waiting for a connection")).toBeTruthy();
    await s.becomes({ connection: "offline" });
    goesUp();
    upload.mockClear();
    await s.becomes({ connection: "polling" });
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    expect(screen.queryByText(/waiting for a connection/)).toBeNull();
    expect(screen.getAllByText(/Nothing was sent/).length).toBeGreaterThan(0);
    expect(upload).toHaveBeenCalledTimes(1);
    expect(s.sent("answer")).toEqual([]);
    await fireEvent.press(screen.getByTestId("answer-send"));
    await waitFor(() => expect(s.sent("answer")).toHaveLength(1));
    expect(upload).toHaveBeenCalledTimes(1);
  });

  it("wait on the phone without a connection, also after the app was closed, and go with the next Send", async () => {
    upload.mockRejectedValue(offline());
    const s = await answering();
    await attach("Files", a("plan.pdf"));
    expect(await screen.findByText("4 B · waiting")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect((await screen.findAllByText(/Can't reach the server/)).length).toBeGreaterThan(0);
    expect(s.sent("answer")).toEqual([]);
    const words = unsent.read("src1", "a");
    await screen.unmount();

    // Another run of the app: the words come from the store, the bytes from the phone.
    unsent.keep("src1", "a", words);
    jest.mocked(heldFiles.find).mockImplementation((_, f) => a(f.name, { uri: `file:///held/${f.id}` }));
    goesUp();
    upload.mockClear();
    const again = await openArtifact(asking("a"));
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    expect(upload).toHaveBeenCalledTimes(1);
    expect(again.sent("answer")).toEqual([]);
    await fireEvent.press(screen.getByTestId("answer-send"));
    await waitFor(() =>
      expect(again.sent("answer")).toEqual([{ params: { id: "a" }, body: { choice: "Red", files: [refOf("plan.pdf")] } }]),
    );
  });

  it("that the phone cleared are named to add again", async () => {
    unsent.keep("src1", "a", { choice: "Red", files: JSON.stringify([{ id: "1", name: "plan.pdf", size: 4, type: "application/pdf" }]) });
    await openArtifact(asking("a"));
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(screen.getByText("Not uploaded")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect((await screen.findAllByText(/plan.pdf didn't finish uploading. Add it again, or remove it/)).length).toBeGreaterThan(0);
    jest.mocked(pickFiles).mockResolvedValueOnce([a("plan.pdf")]);
    await fireEvent.press(button("Add plan.pdf again"));
    await fireEvent.press(screen.getByRole("menuitem", { name: "Files" }));
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    expect(screen.getAllByTestId("attached-file")).toHaveLength(1);
  });

  it("that are pictures show again once they moved to the app's folder, when the first try came too early", async () => {
    let held = () => undefined as void;
    jest
      .mocked(heldFiles.hold)
      .mockImplementation((_, source) => new Promise((done) => (held = () => done({ ...source, uri: "file:///held/1" }))));
    await answering();
    await attach("Photos and videos", photo);
    const picture = () => screen.queryByTestId("attached-picture", { includeHiddenElements: true });
    expect(picture()!.props.source).toEqual({ uri: "file:///picked/shot.webp" });
    await fireEvent(picture()!, "error");
    expect(picture()).toBeNull();
    await act(async () => held());
    await screen.findByText("4 B · ready");
    expect(picture()!.props.source).toEqual({ uri: "file:///held/1" });
  });

  it("come off again, and go from the phone", async () => {
    await answering();
    await attach("Files", a("plan.pdf"));
    await fireEvent.press(button("Remove plan.pdf"));
    expect(screen.queryByTestId("attached-file")).toBeNull();
    expect(heldFiles.drop).toHaveBeenCalled();
    expect(unsent.read("src1", "a").files).toBeUndefined();
  });

  it("are refused with the reason: a secret, or the camera is off; nothing is said when you pick none", async () => {
    await answering();
    await attach("Files", a(".env"));
    expect(screen.getByRole("alert")).toHaveTextContent(".env looks like a secret. Not added.");
    await attach("Files");
    expect(screen.queryByRole("alert")).toBeNull();
    jest.mocked(pickToAttach).mockRejectedValueOnce(new PlainError("Camera access is off"));
    await fireEvent.press(button("Photos and videos"));
    await fireEvent.press(screen.getByRole("menuitem", { name: "Take a photo or video" }));
    expect(await screen.findByText("Camera access is off.")).toBeTruthy();
  });

  it("the server refuses for their size offer no other try, and what went wrong goes with them", async () => {
    upload.mockRejectedValue(new ApiError("invalid", "big.gif is over the 25 MB limit", 400));
    await answering();
    await attach("Files", a("big.gif"));
    expect(await screen.findByText(/^big\.gif is over/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Try again: big.gif" })).toBeNull();
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect((await screen.findAllByText(/^big\.gif is over/)).length).toBeGreaterThan(0);
    await fireEvent.press(button("Remove big.gif"));
    expect(screen.queryByText(/is over the 25 MB limit/)).toBeNull();
  });

  it("that were lost are replaced by the one picked for them, whatever its name", async () => {
    unsent.keep("src1", "a", { choice: "Red", files: JSON.stringify([{ id: "1", name: "lost.pdf", size: 4, type: "application/pdf" }]) });
    await openArtifact(asking("a"));
    await fireEvent.press(screen.getByTestId("ask-note"));
    jest.mocked(pickFiles).mockResolvedValueOnce([a("new name.pdf")]);
    await fireEvent.press(button("Add lost.pdf again"));
    await fireEvent.press(screen.getByRole("menuitem", { name: "Files" }));
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    expect(screen.getAllByTestId("attached-file")).toHaveLength(1);
  });

  it("that still go up when you skip are ready for Answer after all", async () => {
    let done: (refs: FileRef[]) => void = () => undefined;
    upload.mockImplementation(() => new Promise((r) => (done = r)));
    const s = await answering();
    await attach("Files", a("plan.pdf"));
    await fireEvent.press(within(screen.getByTestId("answer-sheet")).getByRole("button", { name: "Close" }));
    await fireEvent.press(screen.getByTestId("question-skip"));
    const view = asking("a");
    view.questions[0]!.status = "answered";
    view.replies = [aReply({ kind: "answer", question: "a", skipped: true, text: "", delivered: true })];
    await s.arrives(view);
    await fireEvent.press(button("Answer after all"));
    expect(off("answer-send")).toBe(true);
    await act(async () => done([refOf("plan.pdf")]));
    expect(off("answer-send")).toBe(false);
    expect(screen.getByText("4 B · ready")).toBeTruthy();
  });

  it("leave the phone with a sign-out that comes while they are being kept", async () => {
    let kept: () => void = () => undefined;
    jest.mocked(heldFiles.hold).mockImplementation((_, source) => new Promise((r) => (kept = () => r(source))));
    await answering();
    await attach("Files", a("plan.pdf"));
    await act(async () => {
      await unsent.forget("src1");
      kept();
    });
    expect(heldFiles.drop).toHaveBeenCalled();
    expect(unsent.all("src1")).toEqual([]);
  });

  it("wait in the queue where the server takes them together, and don't where it would lose them", async () => {
    await answering({}, ["questions", "queued-files"]);
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    await fireEvent.press(screen.getByTestId("answer-queue"));
    await waitFor(() => expect(unsent.read("src1", "a")).toMatchObject({ choice: "Red", queued: "1" }));
    expect(screen.getByText("Red · 1 file")).toBeTruthy();
    // The phone keeps its copy until the answer is sent: the server lets go of it after a day.
    expect(heldFiles.drop).not.toHaveBeenCalled();
    await screen.unmount();
    await unsent.forget("src1");

    await answering();
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    await fireEvent.press(screen.getByTestId("answer-queue"));
    expect((await screen.findAllByText(/This server can't send files with several answers together/)).length).toBeGreaterThan(0);
    expect(unsent.read("src1", "a").queued).toBeFalsy();
  });
});

it("files that waited for days in the queue go up again from the phone's copy, also after a restart, before Send all", async () => {
  const features = ["questions", "queued-files"];
  await answering({}, features);
  await attach("Take a photo or video", photo);
  await screen.findByText("4 B · ready");
  await fireEvent.press(screen.getByTestId("answer-queue"));
  await waitFor(() => expect(unsent.read("src1", "a").queued).toBe("1"));
  await screen.unmount();

  const later = Date.now() + 3 * 24 * 3_600_000;
  const clock = jest.spyOn(Date, "now").mockImplementation(() => later);
  try {
    const held = { ...photo, uri: "file:///held/shot.webp" };
    jest.mocked(heldFiles.find).mockReturnValue(held);
    const order: string[] = [];
    upload.mockClear().mockImplementation(async (_, items) => {
      order.push("up");
      return items.map((i) => refOf(i.name));
    });
    const send = () => {
      order.push("sent");
      return { replies: [{}], open: 0 };
    };
    // Another start of the app: it knows the photo only by what it kept.
    const s = await openArtifact(asking("a"), { "send-answers": send }, features);
    expect(heldFiles.drop).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("question-send-all"));
    await waitFor(() => expect(order).toEqual(["up", "sent"]));
    expect(upload.mock.calls[0]![1]).toEqual([held]);
    expect(s.sent("send-answers")).toMatchObject([{ body: { answers: [{ choice: "Red", files: [refOf("shot.webp")] }] } }]);
    await waitFor(() => expect(heldFiles.drop).toHaveBeenCalledTimes(1));
  } finally {
    clock.mockRestore();
  }
});

describe("files with a comment", () => {
  const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
  const store = {
    read: (key: string) => unsent.read("src1", key),
    keep: (key: string, words: Parameters<typeof unsent.keep>[2]) => unsent.keep("src1", key, words),
  };

  it("go with it once it has words, and none stay for the next", async () => {
    const client = fakeClient({ "add-reply": () => ({ reply: "r1" }) });
    await renderInApp(<CommentSheet target={target} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} />, { client });
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    expect(off("comment-send")).toBe(true);
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Here");
    expect(screen.getByText("plan.pdf")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("comment-send"));
    expect(client.call).toHaveBeenCalledWith("add-reply", { body: expect.objectContaining({ text: "Here", files: [refOf("plan.pdf")] }) });
    expect(screen.queryByTestId("attached-file")).toBeNull();
  });

  it("stay with the picture they were added to, and don't show at the one beside it", async () => {
    const at = (quote: string) => ({ postId: "p1", spot: { attachment: 0, block: "shots", quote } });
    const sheet = (quote: string) => <CommentSheet target={at(quote)} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} />;
    const first = await renderInApp(sheet("Image 1"));
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    await first.unmount();
    const second = await renderInApp(sheet("Image 2"));
    expect(screen.queryByText("plan.pdf")).toBeNull();
    await second.unmount();
    await renderInApp(sheet("Image 1"));
    expect(screen.getByText("plan.pdf")).toBeTruthy();
    expect(store.read("p1.comment").files).toBeUndefined();
  });

  it("are handed on when it waits with the others", async () => {
    const onQueue = jest.fn();
    const client = fakeClient({ version: () => ({ features: ["queued-files"] }) });
    await renderInApp(<CommentSheet target={target} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} onQueue={onQueue} />, { client });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Here");
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    await fireEvent.press(screen.getByTestId("comment-queue"));
    await waitFor(() => expect(onQueue).toHaveBeenCalledWith(target, "Here", undefined, [expect.objectContaining(refOf("plan.pdf"))]));
    expect(screen.queryByTestId("attached-file")).toBeNull();
  });

  it("wait with what it says once they are up, not with what it said at the press", async () => {
    let answer: () => void = () => undefined;
    const client = fakeClient({ version: () => new Promise((r) => (answer = () => r({ features: ["queued-files"] }))) });
    const onQueue = jest.fn();
    await renderInApp(<CommentSheet target={target} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} onQueue={onQueue} />, { client });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "First");
    await attach("Files", a("plan.pdf"));
    await screen.findByText("4 B · ready");
    await fireEvent.press(screen.getByTestId("comment-queue"));
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Second");
    await act(async () => answer());
    expect(onQueue).toHaveBeenCalledWith(target, "Second", undefined, [expect.objectContaining(refOf("plan.pdf"))]);
  });

  it("can't be changed while its files are being kept", async () => {
    let answer: () => void = () => undefined;
    const client = fakeClient({ version: () => new Promise((r) => (answer = () => r({ features: ["queued-files"] }))) });
    keepComment(store, "p1", { text: "Here", files: [refOf("old.pdf")] });
    const [comment] = commentsOf(store.read, "p1");
    await renderInApp(<ChangeComment comment={comment!} postId="p1" store={store} onClose={jest.fn()} />, { client });
    await fireEvent.press(screen.getByTestId("change-comment-keep"));
    expect(screen.getByTestId("change-comment-text").props.editable).toBe(false);
    await act(async () => answer());
    expect(screen.getByTestId("change-comment-text").props.editable).toBe(true);
  });

  it("stay with a comment as it was when the change is closed while it is still being kept", async () => {
    keepComment(store, "p1", { text: "Here", files: [refOf("old.pdf")] });
    const [comment] = commentsOf(store.read, "p1");
    let answer: () => void = () => undefined;
    const version = () => new Promise((r) => (answer = () => r({ features: ["queued-files"] })));
    const sheet = <ChangeComment comment={comment!} postId="p1" store={store} onClose={jest.fn()} />;
    const open = await renderInApp(sheet, { client: fakeClient({ version }) });
    await fireEvent.changeText(screen.getByTestId("change-comment-text"), "There");
    await fireEvent.press(screen.getByTestId("change-comment-keep"));
    await open.unmount();
    await act(async () => answer());
    expect(commentsOf(store.read, "p1")).toEqual([comment]);
    expect(heldFiles.drop).not.toHaveBeenCalled();
  });

  it("can be changed while it waits, and stay as they were when that is closed", async () => {
    keepComment(store, "p1", { text: "Here", files: [refOf("old.pdf")] });
    const [comment] = commentsOf(store.read, "p1");
    const client = fakeClient({ version: () => ({ features: ["queued-files"] }) });
    const sheet = <ChangeComment comment={comment!} postId="p1" store={store} onClose={jest.fn()} />;
    const first = await renderInApp(sheet, { client });
    await fireEvent.press(button("Remove old.pdf"));
    await first.unmount();
    expect(commentsOf(store.read, "p1")[0]!.files).toEqual([refOf("old.pdf")]);
    await renderInApp(sheet, { client });
    await attach("Files", a("new.pdf"));
    await waitFor(() => expect(screen.getAllByText("4 B · ready")).toHaveLength(2));
    await fireEvent.press(screen.getByTestId("change-comment-keep"));
    await waitFor(() => expect(commentsOf(store.read, "p1")[0]!.files).toMatchObject([refOf("old.pdf"), refOf("new.pdf")]));
  });
});

it("files go with a request for changes, and none with an approval", async () => {
  const client = fakeClient({ answer: () => ({ reply: "r9" }), version: () => ({ features: [] }) });
  const q = aQuestion({ review: true, choices: undefined });
  await renderInApp(<ReviewCard threadId="t1" q={q} agent="codex" onDone={jest.fn()} />, { client });
  expect(screen.queryByRole("button", { name: /^Attach files/ })).toBeNull();
  await fireEvent.press(screen.getByTestId("ask-changes"));
  await attach("Photos and videos", photo);
  await screen.findByText("4 B · ready");
  await fireEvent.changeText(screen.getByTestId("ask-note"), "Like this");
  await fireEvent.press(button("Send"));
  await waitFor(() =>
    expect(client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Like this", files: [refOf("shot.webp")] },
    }),
  );
  expect(unsent.read("src1", wordsKey.changes("q1"))).toEqual({});
});

it("an approval sends none of the files of a request for changes begun before it, and they leave the phone", async () => {
  const client = fakeClient({ answer: () => ({ reply: "r9" }), version: () => ({ features: [] }) });
  const q = aQuestion({ review: true, choices: undefined });
  await renderInApp(<ReviewCard threadId="t1" q={q} agent="codex" onDone={jest.fn()} />, { client });
  // Another card of the same question wrote it.
  await act(async () =>
    unsent.keep("src1", wordsKey.changes("q1"), { files: JSON.stringify([{ id: "1", ...refOf("shot.webp"), ref: refOf("shot.webp") }]) }),
  );
  await fireEvent.press(screen.getByTestId("approve"));
  await waitFor(() => expect(client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { verdict: "approve" } }));
  expect(unsent.read("src1", wordsKey.changes("q1"))).toEqual({});
  expect(heldFiles.drop).toHaveBeenCalledTimes(1);
});

it("a decision whose files still go up doesn't take along a comment queued after the press", async () => {
  const keep = (text: string) =>
    keepComment({ read: (k) => unsent.read("src1", k), keep: (k, w) => unsent.keep("src1", k, w) }, "p1", { text });
  keep("First");
  let done: (refs: FileRef[]) => void = () => undefined;
  upload.mockRejectedValueOnce(offline()).mockImplementation(() => new Promise((r) => (done = r)));
  const view = aView({ questions: [aQuestion({ id: "q1", post_id: "p1", review: true, choices: undefined })] });
  const s = await openArtifact(view, { "send-answers": () => ({ replies: [{}], open: 0 }) }, ["questions", "queued-files"]);
  await fireEvent.press(screen.getByTestId("ask-changes"));
  await attach("Photos and videos", photo);
  await screen.findByText("4 B · waiting");
  await fireEvent.press(button("Send"));
  await screen.findByRole("progressbar");
  await act(async () => keep("Later"));
  await act(async () => done([refOf("shot.webp")]));
  await waitFor(() => expect(s.sent("send-answers")).toHaveLength(1));
  expect(s.sent("send-answers")[0]).toMatchObject({
    body: { comments: [{ text: "First" }], review: { verdict: "request_changes", files: [refOf("shot.webp")] } },
  });
});
