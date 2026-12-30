// Files attached to an answer, a comment or a decision: every state of the row, and what is sent.
import { act, cleanup, createEvent, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Routes } from "../../../app/test/helpers.tsx";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const UPLOAD = "POST /api/v1/uploads";
const pdf = (name: string, size = 4) => new File(["x".repeat(size)], name, { type: "application/pdf" });
const stored = { [UPLOAD]: () => ({ body: { uploads: [] } }) };
const version = (...features: string[]) => ({ "GET /api/v1/version": () => ({ body: { features } }) });
const answered = { "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }) };

/** An upload that goes on until the test ends it. */
function held() {
  let end = (_: { status?: number; body?: unknown }) => undefined as void;
  const answer = new Promise<{ status?: number; body?: unknown }>((done) => (end = done));
  return {
    routes: { [UPLOAD]: () => answer } as Routes,
    end: (r = { body: { uploads: [] } } as { status?: number; body?: unknown }) => act(async () => end(r)),
  };
}
const away = () => {
  throw new TypeError("Failed to fetch");
};

const asked = () => threadView("t1", { questions: [question("q_1")] });
const card = async () => screen.findByRole("region", { name: /^Claude Code asks/ });
const form = async () => within(await card()).getByRole("form");
const attachIn = async (el: HTMLElement, ...files: File[]) => {
  const input = await waitFor(() => {
    const found = el.querySelector<HTMLInputElement>('input[type="file"]');
    if (!found) throw new Error("no Attach yet");
    return found;
  });
  await act(async () => void fireEvent.change(input, { target: { files } }));
};
const list = () => screen.findByRole("list", { name: "Attached files" });
const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });
const send = (name: string | RegExp = /^Send/) =>
  within(document.querySelector<HTMLElement>(".cz-send")!).getByRole<HTMLButtonElement>("button", { name });

beforeEach(() => {
  URL.createObjectURL = vi.fn(() => "blob:made");
  URL.revokeObjectURL = vi.fn();
});
afterEach(() => localStorage.clear());

describe("files attached to an answer", () => {
  it("stops a file still uploading when its question is dismissed", async () => {
    const up = held();
    const q = question("q_1", { asked_by: { session_id: "s_1", agent: "claude-code", ended: true } });
    const { services, update } = openArtifact(threadView("t1", { questions: [q] }), {
      ...up.routes,
      "POST /api/v1/questions/q_1/dismiss": () => {
        update(threadView("t1"));
        return { body: {} };
      },
    });
    const upload = vi.spyOn(services, "upload");
    await attachIn(await form(), pdf("plan.pdf"));
    const signal = upload.mock.calls[0]?.[1]?.signal;
    expect(signal?.aborted).toBe(false);
    fireEvent.click(button("Dismiss"));
    await waitFor(() => expect(screen.queryByText("Retry or quarantine?")).toBeNull());
    await up.end();
    expect(signal?.aborted).toBe(true);
  });

  it("counts picked files on the clip and resets the photo filter", async () => {
    openArtifact(asked(), stored);
    const el = await form();
    const input = el.querySelector<HTMLInputElement>("input[type=file]")!;
    const click = vi.spyOn(input, "click");
    const clip = button("Attach files");
    expect(clip.textContent).toBe("");
    fireEvent.click(button("Photos and videos"));
    expect(input.accept).toBe("image/*,video/*");
    fireEvent.click(clip);
    expect(input.accept).toBe("");
    expect(click).toHaveBeenCalledTimes(2);
    await attachIn(el, pdf("a.pdf"), pdf("b.pdf"));
    await list();
    expect(button("Attach files, 2 attached").textContent).toBe("2");
    fireEvent.click(button("Remove a.pdf"));
    expect(button("Attach files, 1 attached").textContent).toBe("1");
    fireEvent.click(button("Remove b.pdf"));
    expect(button("Attach files").textContent).toBe("");
  });

  it("keep one Attach button from the start: what loads later doesn't take its place", async () => {
    openArtifact(asked(), stored);
    const row = (await form()).querySelector(".cz-attach-row")!;
    const first = row.querySelector("button");
    await attachIn(await form(), pdf("plan.pdf"));
    await list();
    expect(button("Attach files, 1 attached")).toBe(first);
  });

  it("clear the progress hint without advertising the limit when the upload finishes", async () => {
    const up = held();
    openArtifact(asked(), {
      ...up.routes,
      ...version("share", "questions"),
      "GET /api/v1/artifacts/t1/sharing": () => ({ body: { role: "owner", people: [], links: [], copies: [] } }),
    });
    await screen.findByRole("button", { name: "Attach an artifact" });
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    await attachIn(await form(), pdf("plan.pdf"));
    const hint = await screen.findByText("1 file still uploading");
    await up.end();
    await screen.findByText("4 B · ready");
    expect(hint.isConnected).toBe(true);
    expect(hint.textContent).toBe("");
  });

  it("go up at once and are sent with it", async () => {
    const { f } = openArtifact(asked(), { ...stored, ...answered });
    await attachIn(await form(), pdf("plan.pdf"));
    expect((await list()).textContent).toContain("plan.pdf");
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    // Files alone are no answer.
    expect(send().disabled).toBe(true);
    expect(screen.getByText("Write a few words to go with the files.")).toBeTruthy();
    expect(within(await card()).getByRole("textbox")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    expect(screen.queryByText("Write a few words to go with the files.")).toBeNull();
    fireEvent.click(send());
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]!.body).toMatchObject({
      choice: "Retry once",
      files: [{ name: "plan.pdf", size: 4 }],
    });
    await waitFor(() => expect(screen.queryByRole("list", { name: "Attached files" })).toBeNull());
  });

  it("hold Send, by mouse and by keyboard, until they are up", async () => {
    const up = held();
    const { f } = openArtifact(asked(), { ...up.routes, ...answered });
    await attachIn(await form(), pdf("plan.pdf"));
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    // The button keeps its words, so that nothing beside it moves.
    expect(send(/^Sendenter$|^Send$/).disabled).toBe(true);
    expect(screen.getByText("1 file still uploading")).toBeTruthy();
    expect(screen.getByRole("progressbar", { name: "Uploading plan.pdf" }).getAttribute("aria-valuenow")).toBe("0");
    fireEvent.keyDown(within(await card()).getByRole("textbox"), { key: "Enter", ctrlKey: true });
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
    await up.end();
    await waitFor(() => expect(send().disabled).toBe(false));
    expect(screen.queryByRole("progressbar")).toBeNull();
    // Heard once, not for every percent.
    expect(document.querySelector(".cz-attach [aria-live]")!.textContent).toBe("1 file ready");
  });

  it("that failed say why, and go up again when asked", async () => {
    let full = true;
    openArtifact(asked(), {
      [UPLOAD]: () =>
        full ? { status: 507, body: { error: { kind: "unavailable", message: "The disk is full" } } } : { body: { uploads: [] } },
    });
    await attachIn(await form(), pdf("plan.pdf"));
    expect(await screen.findByText(/^The disk is full/)).toBeTruthy();
    expect(document.querySelector(".cz-attach [aria-live]")!.textContent).toBe("plan.pdf not uploaded");
    full = false;
    fireEvent.click(button("Try again: plan.pdf"));
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
  });

  it("that failed for one reason say it once, and each only that it is not up", async () => {
    openArtifact(asked(), {
      [UPLOAD]: () => ({ status: 507, body: { error: { kind: "unavailable", message: "The disk is full" } } }),
    });
    await attachIn(await form(), pdf("a.pdf"), pdf("b.pdf"));
    await waitFor(() => expect(screen.getAllByText("Not uploaded")).toHaveLength(2));
    expect(screen.getAllByText(/The disk is full/)).toHaveLength(1);
    // The form says it after a Send, and then not the row as well.
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send());
    expect((await within(await card()).findByRole("alert")).textContent).toContain("The disk is full");
    expect(screen.getAllByText(/The disk is full/)).toHaveLength(1);
  });

  it("wait without a connection, and go with the next Send", async () => {
    let gone = true;
    const { f } = openArtifact(asked(), { [UPLOAD]: () => (gone ? away() : { body: { uploads: [] } }), ...answered });
    await attachIn(await form(), pdf("plan.pdf"));
    expect(await screen.findByText("4 B · waiting")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send());
    expect((await within(await card()).findByRole("alert")).textContent).toMatch(/Nothing was sent\. Your words are kept here\./);
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
    gone = false;
    expect(screen.getByText("4 B · waiting")).toBeTruthy();
    fireEvent.click(send());
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]!.body).toMatchObject({ files: [{ name: "plan.pdf" }] });
  });

  it("go up by themselves once the connection is back, while the answer waits for Send, and only their line goes", async () => {
    let gone = true;
    const { f } = openArtifact(asked(), { [UPLOAD]: () => (gone ? away() : { body: { uploads: [] } }), ...answered });
    await attachIn(await form(), pdf("a.pdf"), pdf("b.pdf"));
    await waitFor(() => expect(screen.getAllByText("4 B · waiting")).toHaveLength(2));
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send());
    await within(await card()).findByRole("alert");
    expect(screen.getByText("2 files waiting for a connection")).toBeTruthy();
    const before = f.of("POST", "/api/v1/uploads").length;
    gone = false;
    act(() => void window.dispatchEvent(new Event("online")));
    await waitFor(() => expect(screen.getAllByText("4 B · ready")).toHaveLength(2));
    expect(within(await card()).getByRole("alert").textContent).toContain("Nothing was sent");
    expect(screen.queryByText(/waiting for a connection/)).toBeNull();
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(before + 2);
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
    fireEvent.click(send());
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(before + 2);
  });

  it("survive a reload when they were up, and are named to add again when not", async () => {
    openArtifact(asked(), stored);
    await attachIn(await form(), pdf("up.pdf"));
    await screen.findByText("4 B · ready");
    cleanup();
    openArtifact(asked(), { [UPLOAD]: away });
    await attachIn(await form(), pdf("lost.pdf"));
    await screen.findByText("4 B · waiting");
    cleanup();
    openArtifact(asked(), stored);
    expect(await screen.findByText("4 B · ready")).toBeTruthy();
    expect(screen.getByText("Not uploaded")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send());
    expect((await within(await card()).findByRole("alert")).textContent).toContain(
      "lost.pdf didn't finish uploading. Add it again, or remove it",
    );
    expect(button("Add lost.pdf again")).toBeTruthy();
    await attachIn(await form(), pdf("lost.pdf"));
    await waitFor(() => expect(screen.getAllByText("4 B · ready")).toHaveLength(2));
  });

  it("asks before the page closes while bytes could be lost, and not once they are up", async () => {
    const up = held();
    openArtifact(asked(), up.routes);
    const leaves = () => {
      const e = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(e);
      return !e.defaultPrevented;
    };
    await attachIn(await form(), pdf("plan.pdf"));
    expect(leaves()).toBe(false);
    await up.end();
    await screen.findByText("4 B · ready");
    expect(leaves()).toBe(true);
  });

  it("the server refuses for their size offer no other try, and what went wrong goes with them", async () => {
    const tooLarge = { error: { kind: "invalid", message: "big.gif is 26 MB, over the 25 MB limit for files" } };
    openArtifact(asked(), { [UPLOAD]: () => ({ status: 400, body: tooLarge }) });
    await attachIn(await form(), pdf("big.gif"));
    expect(await screen.findByText(/^big\.gif is 26 MB/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Try again: big.gif" })).toBeNull();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(send());
    expect((await within(await card()).findByRole("alert")).textContent).toContain("over the 25 MB limit");
    fireEvent.click(button("Remove big.gif"));
    expect(within(await card()).queryByRole("alert")).toBeNull();
  });

  it("that were lost are replaced by the one picked for them, whatever its name", async () => {
    const lost = { id: "1", name: "lost.pdf", size: 4, type: "application/pdf" };
    localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ files: JSON.stringify([lost]) }));
    openArtifact(asked(), stored);
    fireEvent.click(await screen.findByRole("button", { name: "Add lost.pdf again" }));
    await attachIn(await form(), pdf("new name.pdf"));
    await screen.findByText("4 B · ready");
    const names = within(await list()).getAllByRole("listitem");
    expect(names.map((n) => n.querySelector("b")!.textContent)).toEqual(["new name.pdf"]);
  });

  it("come off again, and the focus goes to the next file, then to Attach", async () => {
    openArtifact(asked(), stored);
    await attachIn(await form(), pdf("a.pdf"), pdf("b.pdf"));
    await waitFor(() => expect(screen.getAllByText("4 B · ready")).toHaveLength(2));
    fireEvent.click(button("Remove a.pdf"));
    expect(document.activeElement).toBe(button("Remove b.pdf"));
    fireEvent.click(button("Remove b.pdf"));
    expect(document.activeElement).toBe(button("Attach files"));
    expect(screen.queryByRole("list", { name: "Attached files" })).toBeNull();
  });

  it("are refused with the reason when secret, empty or one too many", async () => {
    openArtifact(asked(), stored);
    await attachIn(await form(), pdf(".env"), pdf("none.pdf", 0));
    const said = await waitFor(() => document.querySelector(".cz-attach [role=alert]")!.textContent);
    expect(said).toContain(".env looks like a secret. Not added.");
    expect(said).toContain("none.pdf is empty. Not added.");
    await attachIn(await form(), ...Array.from({ length: 21 }, (_, i) => pdf(`${i + 1}.pdf`)));
    expect(await screen.findByText("21.pdf wasn't added. You can attach up to 20 files.")).toBeTruthy();
    expect(within(await list()).getAllByRole("listitem")).toHaveLength(20);
  });

  it("can be pasted or dropped on the card; pasted words stay words", async () => {
    openArtifact(asked(), stored);
    const at = await form();
    await waitFor(() => expect(button("Attach files").disabled).toBe(false));
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    const box = within(at).getByRole("textbox");
    const words = createEvent.paste(box, { clipboardData: { files: [] } });
    fireEvent(box, words);
    expect(words.defaultPrevented).toBe(false);
    await act(async () => void fireEvent.paste(box, { clipboardData: { files: [pdf("pasted.pdf")] } }));
    const drag = { dataTransfer: { types: ["Files"], files: [pdf("dropped.pdf")] } };
    fireEvent.dragOver(at, drag);
    expect(at.hasAttribute("data-over")).toBe(true);
    await act(async () => void fireEvent.drop(at, drag));
    expect(at.hasAttribute("data-over")).toBe(false);
    const names = within(await list()).getAllByRole("listitem");
    expect(names.map((n) => n.querySelector("b")!.textContent)).toEqual(["pasted.pdf", "dropped.pdf"]);
  });

  it("that are videos say what goes along with them", async () => {
    openArtifact(asked(), stored);
    await attachIn(await form(), new File(["film"], "walk.mov", { type: "video/quicktime" }));
    expect(await screen.findByText(/Videos keep the place and time/)).toBeTruthy();
  });
});

describe("files in the queue", () => {
  it("wait with an answer on a server that takes them together", async () => {
    openArtifact(asked(), { ...stored, ...version("questions", "queued-files") });
    await attachIn(await form(), pdf("plan.pdf"));
    await screen.findByText("4 B · ready");
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
    expect((await screen.findByRole("region", { name: "Waiting to be sent" })).textContent).toContain("1 file");
  });

  it("wait with what the answer says once they are up, not with what it said at the press", async () => {
    const up = held();
    let offline = true;
    const upload = (r: Parameters<NonNullable<Routes[string]>>[0]) => (offline ? away() : up.routes[UPLOAD]!(r));
    openArtifact(asked(), { ...version("questions", "queued-files"), [UPLOAD]: upload });
    const at = await form();
    await attachIn(at, pdf("late.pdf"));
    await screen.findByText("4 B · waiting");
    const box = within(at).getByRole("textbox");
    fireEvent.change(box, { target: { value: "Before" } });
    offline = false;
    fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
    await screen.findByRole("progressbar");
    fireEvent.change(box, { target: { value: "Later" } });
    await up.end();
    expect((await screen.findByRole("region", { name: "Waiting to be sent" })).textContent).toContain("Later");
  });

  it("stay in the tab while they wait: the server lets go of them after a day", async () => {
    openArtifact(asked(), { ...stored, ...version("questions", "queued-files") });
    await attachIn(await form(), new File(["shot"], "shot.png", { type: "image/png" }));
    await screen.findByText("4 B · ready");
    expect(document.querySelector(".cz-att-file img")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
    const waiting = await screen.findByRole("region", { name: "Waiting to be sent" });
    fireEvent.click(within(waiting).getByRole("button", { name: /^Change/ }));
    expect((await list()).textContent).toContain("shot.png");
    expect(document.querySelector(".cz-att-file img")).toBeTruthy();
  });

  it("don't on an older server, which says so instead of losing them; without files the queue works as before", async () => {
    openArtifact(asked(), { ...stored, ...version("questions") });
    await attachIn(await form(), pdf("plan.pdf"));
    await screen.findByText("4 B · ready");
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
    expect(await screen.findByText(/This server can't send files with several answers together/)).toBeTruthy();
    fireEvent.click(button("Remove plan.pdf"));
    fireEvent.click(button("Add to queue"));
    expect(await screen.findByRole("region", { name: "Waiting to be sent" })).toBeTruthy();
  });
});

describe("files attached elsewhere", () => {
  it("go alone with a comment on the whole version", async () => {
    const { f } = openArtifact(threadView("t1"), { ...stored, "POST /api/v1/replies": () => ({ body: { reply: "r_1" } }) });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog");
    await attachIn(dialog, pdf("plan.pdf"));
    await screen.findByText("4 B · ready");
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
    const { body } = f.of("POST", "/api/v1/replies")[0]!;
    expect(body).toMatchObject({ kind: "note", files: [{ name: "plan.pdf" }] });
    expect(body).not.toHaveProperty("text");
  });

  it("ask before the page closes also once the dialog was closed, and not once they are up", async () => {
    const up = held();
    openArtifact(threadView("t1", { questions: [] }), up.routes);
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog", { name: "Comment" });
    await attachIn(dialog, pdf("plan.pdf"));
    await within(dialog).findByRole("progressbar");
    fireEvent.keyDown(dialog, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const asks = () => !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
    expect(asks()).toBe(true);
    await up.end();
    await waitFor(() => expect(asks()).toBe(false));
  });

  it("need words with a comment on a part", async () => {
    const text = (name: string, label: string) => ({
      name,
      block: "text",
      label,
      heading: label,
      value: { md: "", html: `<p>${label}</p>` },
    });
    const slots = [text("steps", "Steps"), text("risks", "Risks")];
    const pages = [
      { id: "one", title: "One", slots: ["steps"] },
      { id: "two", title: "Two", slots: ["risks"] },
    ];
    const data = { template: "@pages", version: 1, slots, pages };
    const post = { id: "p_1", seq: 1, title: "Plan", created_at: 1, attachments: [{ index: 0, template: "@pages", version: 1, data }] };
    openArtifact({ ...threadView("t1"), posts: [post] }, stored);
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = await screen.findByRole("dialog");
    await attachIn(dialog, pdf("plan.pdf"));
    await screen.findByText("4 B · ready");
    const add = within(dialog).getByRole<HTMLButtonElement>("button", { name: "Send" });
    expect(add.disabled).toBe(false);
    fireEvent.click(within(dialog).getByRole("button", { name: /^Steps/ }));
    expect(add.disabled).toBe(true);
    expect(within(dialog).getByText("Write a few words to go with the files.")).toBeTruthy();
  });

  it("of a decision that still go up don't take along a comment queued after the press", async () => {
    const at = "cadenza.unsent/home/answer/p_1.comments";
    const put = (...texts: string[]) =>
      localStorage.setItem(at, JSON.stringify({ list: JSON.stringify(texts.map((text) => ({ id: text, text }))) }));
    put("First");
    const up = held();
    let offline = true;
    const upload = (r: Parameters<NonNullable<Routes[string]>>[0]) => (offline ? away() : up.routes[UPLOAD]!(r));
    const review = question("q_review", { review: true, choices: undefined });
    const { f } = openArtifact(threadView("t1", { questions: [review] }), {
      ...version("questions", "queued-files"),
      [UPLOAD]: upload,
      "POST /api/v1/threads/t1/answers": () => ({ body: { replies: [], open: 0 } }),
    });
    await screen.findByText("Sends 1 comment");
    fireEvent.click(button(/^Request changes/));
    const dialog = await screen.findByRole("dialog");
    await attachIn(dialog, pdf("review.pdf"));
    await screen.findByText("4 B · waiting");
    offline = false;
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await screen.findByRole("progressbar");
    // Another tab.
    put("First", "Later");
    await up.end();
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/answers")).toHaveLength(1));
    const { comments, review: decision } = f.of("POST", "/api/v1/threads/t1/answers")[0]!.body as {
      comments: { text: string }[];
      review: object;
    };
    expect(comments.map((c) => c.text)).toEqual(["First"]);
    expect(decision).toMatchObject({ files: [{ name: "review.pdf" }] });
  });

  it("go with a request for changes", async () => {
    const review = question("q_1", { review: true, choices: undefined });
    const { f } = openArtifact(threadView("t1", { questions: [review] }), { ...stored, ...answered });
    fireEvent.click(await screen.findByRole("button", { name: /Request changes/ }));
    const dialog = await screen.findByRole("dialog");
    await attachIn(dialog, pdf("plan.pdf"));
    await screen.findByText("4 B · ready");
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Like this" } });
    fireEvent.click(dialog.querySelector<HTMLElement>("button[type=submit]")!);
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]!.body).toMatchObject({
      verdict: "request_changes",
      text: "Like this",
      files: [{ name: "plan.pdf" }],
    });
  });
});
