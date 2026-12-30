// Several people in one artifact: whose each answer, comment and version is, what each may change, and what goes with
// an answer.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Author, LibraryItem, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import type { Routes } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { forgetWords, HOME } from "../../../app/unsentWords.ts";
import { key, openArtifact, ownView, question, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", async () => ({ ...(await import("./idleViewer.ts")), downloadFile: () => undefined }));

const long = { id: "", handle: "long", name: "Long", server: "" };
const mai: Author = { id: "o_2", handle: "mai", name: "Mai", server: "" };
const me: Author = { ...mai, id: "", you: true };

/** The routes of a server that shares artifacts, as `role` sees them; Mai can edit. */
const shared = (role: string, more: Routes = {}): Routes => ({
  "GET /api/v1/version": () => ({ body: { features: ["share", "put-back", "questions"] } }),
  "GET /api/v1/artifacts/t1/sharing": () => ({
    body: { role, owner: long, people: [{ person: mai, role: "edit", state: "in" }], links: [], copies: [] },
  }),
  ...more,
});
const reply = (extra: Partial<ReplyView>): ReplyView => ({
  id: "r_1",
  kind: "answer",
  thread: "t1",
  post: "p_1",
  question: "q_1",
  delivered: true,
  created_at: Date.now() - 60_000,
  ...extra,
});
const answered = (r: Partial<ReplyView>, q: Parameters<typeof question>[1] = {}): ThreadView =>
  threadView("t1", { questions: [question("q_1", { waiting: false, status: "answered", ...q })], replies: [reply(r)] });
const card = (name: RegExp | string) => screen.findByRole("region", { name });
const names = (el: HTMLElement) =>
  within(el)
    .queryAllByRole("button")
    .map((b) => b.textContent);

beforeEach(() => history.replaceState(null, "", "/a/t1"));
afterEach(() => {
  cleanup();
  forgetWords();
  history.replaceState(null, "", "/");
});

describe("who answered", () => {
  it("is named on your artifact, and you may take it back until the agent has it", async () => {
    openArtifact(answered({ choice: "Retry once", author: mai, delivered: false }), shared("owner"));
    const it = await card(/Retry or quarantine/);
    expect(it.textContent).toContain("Mai answered Retry once");
    expect(names(it)).toEqual(["Take back"]);
    expect(it.textContent).toContain("1 min ago");
  });

  it("doesn't call another person's answer yours when you correct it", async () => {
    openArtifact(answered({ choice: "Retry once", author: mai }), shared("owner"));
    const region = await card(/Retry or quarantine/);
    fireEvent.click(await within(region).findByRole("button", { name: "Answer again" }));
    expect(region.textContent).toContain("already has an answer");
  });

  it("counts sent artifacts and never calls somebody else's answer yours when correcting it", async () => {
    openArtifact(answered({ choice: "Retry once", author: mai, artifacts: ["t2", "t3"] }), shared("owner"));
    const answer = await card(/Retry or quarantine/);
    expect.soft(answer.textContent).toContain("Mai answered Retry once · 2 artifacts");
    fireEvent.click(await within(answer).findByRole("button", { name: "Answer again" }));
    expect(answer.textContent).toContain("already has an answer. A new one goes as a correction.");
  });

  it("is named for an approval, a request for changes and a skip", async () => {
    for (const [r, said] of [
      [{ verdict: "approve" }, "Mai approved"],
      [{ verdict: "request_changes", text: "Shorter" }, "Mai requested changes · “Shorter”"],
      [{ skipped: true }, "Mai skipped this"],
    ] as const) {
      openArtifact(answered({ ...r, author: mai }, { review: "verdict" in r }), shared("owner"));
      expect(await screen.findByText((_, el) => !!el?.matches(".cz-answered-text") && !!el.textContent?.startsWith(said))).toBeTruthy();
      cleanup();
    }
  });

  it("lets who can edit answer again only what they answered themselves", async () => {
    openArtifact(answered({ choice: "Retry once" }), shared("edit"));
    await waitFor(async () => expect((await card(/Retry or quarantine/)).textContent).toContain("Long answered Retry once"));
    expect(names(await card(/Retry or quarantine/))).toEqual([]);
    cleanup();
    openArtifact(answered({ choice: "Retry once", author: me }), shared("edit"));
    await screen.findByRole("button", { name: /^Long's/ });
    const mine = await card(/Retry or quarantine/);
    expect(mine.textContent).toContain("You answered Retry once");
    fireEvent.click(within(mine).getByRole("button", { name: "Answer again" }));
    expect(await screen.findByRole("button", { name: /^Send/ })).toBeTruthy();
  });

  it("is told on a comment, and yours carries no name", async () => {
    const view = threadView("t1", {
      replies: [
        reply({ id: "r_1", kind: "note", question: undefined, text: "Too long", author: mai, artifacts: ["t2"] }),
        reply({ id: "r_2", kind: "note", question: undefined, text: "I agree" }),
      ],
    });
    openArtifact(view, shared("owner"));
    const list = await screen.findByLabelText("Replies on this post");
    expect.soft(list.querySelector("#reply-r_1")?.textContent).toContain("Mai · Comment");
    expect(list.querySelector("#reply-r_1")?.textContent).toContain("1 artifact");
    expect(list.querySelector("#reply-r_2 .reply-by")).toBeNull();
  });

  it("changes nothing where you are alone, and on an older server", async () => {
    openArtifact(answered({ choice: "Retry once" }));
    const it = await card(/Retry or quarantine/);
    expect(it.textContent).toContain("You answered Retry once");
    expect(names(it)).toEqual(["Answer again"]);
    expect(screen.queryByRole("button", { name: "Attach an artifact" })).toBeNull();
    expect(screen.queryByText(/first answer counts/)).toBeNull();
  });
});

describe("while the server hasn't said whose the artifact is", () => {
  const approved = answered({ verdict: "approve" }, { review: true });
  const text = (said: string) => screen.findByText((_, el) => !!el?.matches(".cz-answered-text") && !!el.textContent?.startsWith(said));

  it("calls no answer yours and offers no correction, until it is certain", async () => {
    let tell = () => undefined as void;
    const told = new Promise<void>((done) => (tell = done));
    const sharing = async () => {
      await told;
      return { body: { role: "view", owner: long, people: [], links: [], copies: [] } };
    };
    openArtifact(approved, { ...shared("view"), "GET /api/v1/artifacts/t1/sharing": sharing });
    expect(await text("Approved")).toBeTruthy();
    expect(screen.queryByText(/You approved/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Answer again" })).toBeNull();
    tell();
    expect(await text("Long approved")).toBeTruthy();
  });

  it("stays that way when it can't be asked", async () => {
    const { f } = openArtifact(approved, {
      ...shared("view"),
      "GET /api/v1/artifacts/t1/sharing": () => ({ status: 503, body: { error: { kind: "unavailable", message: "busy" } } }),
    });
    expect(await text("Approved")).toBeTruthy();
    await waitFor(() => expect(f.of("GET", "/api/v1/artifacts/t1/sharing").length).toBeGreaterThan(0));
    expect(screen.queryByText(/You approved/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Answer again" })).toBeNull();
  });

  it("keeps the words that belong to an answer until it is certain whose that is", async () => {
    words.keep(HOME, "answer", "q_1", JSON.stringify({ choice: "Retry once" }));
    openArtifact(answered({ choice: "Retry once" }), {
      ...shared("edit"),
      "GET /api/v1/artifacts/t1/sharing": () => ({ status: 503, body: { error: { kind: "unavailable", message: "busy" } } }),
    });
    expect(await text("Answered Retry once")).toBeTruthy();
    expect(words.read(HOME, "answer", "q_1")).toContain("Retry once");
    expect(screen.queryByRole("region", { name: /Not sent/ })).toBeNull();
  });
});

it.each(["owner", "edit"])("keeps a review comment by %s when a new version closes the dialog", async (role) => {
  const q = question("q_r", { review: true, choices: undefined });
  const file = { name: "plan.pdf", sha256: "s", size: 1, type: "application/pdf" };
  const first = { ...threadView("t1").posts[0]!, attachments: [{ index: 0, file }] };
  const view = threadView("t1", { posts: [first], questions: [q] });
  const next = { ...view, posts: [first, { ...first, id: "p_2", seq: 2 }], questions: [{ ...q, status: "replaced" }] };
  const { f, update, services } = openArtifact(view, shared(role));
  fireEvent.click(await screen.findByRole("button", { name: "Add a comment" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Add a comment" }));
  fireEvent.click(dialog.getByRole("button", { name: "plan.pdf" }));
  fireEvent.change(dialog.getByRole("textbox"), { target: { value: "Keep “Friday”" } });
  update(next);
  await act(async () => {
    await services.sync.refreshThread("t1");
  });
  expect(screen.queryByRole("dialog")).toBeNull();
  const copy = () => within(screen.getByRole("region", { name: "Not sent Your comment" }));
  expect((copy().getByRole("textbox") as HTMLTextAreaElement).value).toBe("plan.pdf: Keep “Friday”");
  expect(f.of("POST", "/api/v1/replies")).toEqual([]);
  expect(f.of("POST", "/api/v1/threads/t1/answers")).toEqual([]);
  cleanup();
  openArtifact(next, shared(role));
  await screen.findByText("Not sent");
  fireEvent.click(copy().getByRole("button", { name: "Discard" }));
  expect(words.read(HOME, "answer", "p_1.comment")).toBeNull();
  expect(screen.queryByText("Not sent")).toBeNull();
});

it("sends a comment of who can edit on a version the owner made, without asking who gets it", async () => {
  const base = threadView("t1");
  const posts = [{ ...base.posts[0]!, made_by: { kind: "owner" } }];
  const { f } = openArtifact({ ...base, posts }, shared("edit", { "POST /api/v1/replies": () => ({ body: { reply: "r_9" } }) }));
  await screen.findByRole("button", { name: /^Long's/ });
  fireEvent.keyDown(document.body, { key: "c" });
  const dialog = await screen.findByRole("dialog", { name: "Comment" });
  fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "See this" } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
  await waitFor(() => expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ text: "See this" }));
});

describe("a question several can answer", () => {
  const open = threadView("t1", { questions: [question("q_1")] });

  it("shows queued words to copy when an editor comes back as a viewer", async () => {
    words.keep(HOME, "answer", "q_1", JSON.stringify({ choice: "Retry once", note: "After lunch", queued: "1" }));
    openArtifact(open, shared("view"));
    await screen.findByRole("button", { name: /^Long's/ });
    await screen.findByText("Not answered yet");
    expect(words.read(HOME, "answer", "q_1")).toContain("After lunch");
    expect(screen.queryByRole("button", { name: /Send all/ })).toBeNull();
    expect(document.body.textContent).toContain("After lunch");
    expect(screen.getByRole("button", { name: "Copy" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.queryByText("Not sent")).toBeNull();
  });

  describe("a comment that is being written when the access changes", () => {
    const open = threadView("t1", { questions: [question("q_1", { choices: [] })] });
    const writing = async () => {
      const now = { role: "edit", out: false };
      const gone = { status: 404, body: { error: { kind: "not_found", message: "no such artifact" } } };
      const sharing = (role: string) => shared(role)["GET /api/v1/artifacts/t1/sharing"]!;
      const made = openArtifact(open, {
        ...shared("edit"),
        "GET /api/v1/threads/t1": () => (now.out ? gone : { body: open }),
        "GET /api/v1/artifacts/t1/sharing": (c) => (now.out ? gone : sharing(now.role)(c)),
      });
      fireEvent.change(await screen.findByRole("textbox", { name: "Your answer" }), { target: { value: "After lunch" } });
      key("c");
      fireEvent.change(within(await screen.findByRole("dialog", { name: "Comment" })).getByRole("textbox"), {
        target: { value: "Too long" },
      });
      const change = async (to: Partial<typeof now>) => {
        Object.assign(now, to);
        act(() => void window.dispatchEvent(new Event("online")));
        await act(() => made.services.sync.refreshThread("t1").catch(() => undefined));
      };
      return { ...made, change };
    };
    const copies = () => screen.findAllByRole("textbox", { name: "What you wrote" });
    const texts = async () => (await copies()).map((el) => (el as HTMLTextAreaElement).value);

    it("is offered to copy with the answer once it may only be viewed", async () => {
      const { change } = await writing();
      await change({ role: "view" });
      await waitFor(async () => expect(await texts()).toEqual(["After lunch", "Too long"]));
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.getAllByText("You can only view this now. Your text is still here to copy.")).toHaveLength(2);
      fireEvent.click(screen.getAllByRole("button", { name: "Discard" })[1]!);
      expect(await texts()).toEqual(["After lunch"]);
      expect(words.read(HOME, "answer", "p_1.comment")).toBeNull();
    });

    it("is offered to copy with the answer once the artifact is closed", async () => {
      const { change } = await writing();
      await change({ out: true });
      expect(await screen.findByText("No longer available")).toBeTruthy();
      expect(await texts()).toEqual(["After lunch", "Too long"]);
      expect(screen.getAllByText("This is no longer available. Your text is still here to copy.")).toHaveLength(2);
    });
  });

  it("says that the first answer counts", async () => {
    openArtifact(open, shared("owner"));
    expect(await screen.findByText("You or Mai can answer. The first answer counts.")).toBeTruthy();
  });

  it("shows who was first and keeps your words when your answer came second", async () => {
    let view = open;
    const refused = { status: 409, body: { error: { kind: "conflict", message: "Mai just answered", reason: "just_answered" } } };
    const { services } = openArtifact(
      open,
      shared("owner", {
        "GET /api/v1/threads/t1": () => ({ body: view }),
        "POST /api/v1/questions/q_1/answer": () => {
          view = answered({ choice: "Quarantine both", author: mai });
          return refused;
        },
      }),
    );
    fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
    fireEvent.click(screen.getByRole("button", { name: /^Send/ }));
    await services.sync.refreshThread("t1");
    expect(await screen.findByText("Mai just answered. Your text is still here to copy.")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "What you wrote" }) as HTMLTextAreaElement).value).toBe("Retry once");
    expect(document.querySelector("#answered-q_1")?.textContent).toContain("Mai answered Quarantine both");
  });
});

describe("a version", () => {
  it("says who made it, and who can edit can put an earlier one back", async () => {
    const base = ownView("canvas");
    const posts = [1, 2].map((n) => ({
      ...base.posts[0]!,
      id: `p_${n}`,
      seq: n,
      attachments: [],
      made_by: { kind: n === 1 ? "owner" : "person" },
      ...(n === 2 && { author: me }),
    }));
    const put = vi.fn();
    openArtifact(
      { ...base, posts: posts as ThreadView["posts"] },
      shared("edit", {
        "POST /api/v1/artifacts/t1/put-back": () => {
          put();
          return {
            status: 409,
            body: { error: { kind: "conflict", message: "Long is writing in this note now", artifact_id: "t1", reason: "writing" } },
          };
        },
      }),
    );
    expect(await screen.findByText("By you")).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Edit" })).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "Version 1" }));
    expect(await screen.findByText("By Long")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Restore this version" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Long is writing in this note now");
    expect(put).toHaveBeenCalledOnce();
  });

  it("offers neither to who can only view", async () => {
    const base = ownView("canvas");
    const posts = [1, 2].map((n) => ({ ...base.posts[0]!, id: `p_${n}`, seq: n, attachments: [] }));
    openArtifact({ ...base, posts }, shared("view"));
    await screen.findByRole("button", { name: /^Long's · you can view/ });
    fireEvent.click(screen.getByRole("tab", { name: "Version 1" }));
    expect(await screen.findByText("This is an older version.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Restore this version|^Edit$/ })).toBeNull();
  });
});

describe("an artifact that goes with an answer", () => {
  const row = (id: string, title: string, extra: Partial<LibraryItem> = {}) =>
    ({ id, title, kind: "canvas", author: "you", created_at: 1, updated_at: 1, ...extra }) as LibraryItem;
  const items = [row("t2", "Price list"), row("t1", "This one")];

  it("is picked from yours, says who can read it before you send, and goes with the words", async () => {
    const { f } = openArtifact(
      threadView("t1", { questions: [question("q_1")] }),
      shared("owner", {
        "GET /api/v1/library": () => ({ body: { items } }),
        "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_9" } }),
      }),
    );
    const attach = await screen.findByRole("button", { name: "Attach an artifact" });
    expect.soft(attach.textContent).toBe("");
    expect.soft(attach.closest(".cz-attach-row")).toBe(screen.getByRole("button", { name: "Attach files" }).closest(".cz-attach-row"));
    fireEvent.click(attach);
    const dialog = await screen.findByRole("dialog", { name: "Attach an artifact" });
    fireEvent.click(await within(dialog).findByRole("button", { name: "Price list" }));
    expect(within(dialog).queryByRole("button", { name: "This one" })).toBeNull();
    expect(screen.getByText("Every agent on Claude Code's computer can read this artifact from now on.")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    expect((screen.getByRole("button", { name: /Add to queue/ }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText(/can't be queued/)).toBeTruthy();
    expect(screen.queryByText("Add to queue saves your answer to send later. Skip tells the agent you won't answer.")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /^Send/ }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toMatchObject({ choice: "Retry once", artifacts: ["t2"] }),
    );
    await waitFor(() => expect(words.read(HOME, "answer", "q_1") ?? null).toBeNull());
  });

  it("can be removed again, and the server's no keeps the words", async () => {
    const { f } = openArtifact(
      threadView("t1", { questions: [question("q_1")] }),
      shared("edit", {
        "GET /api/v1/library": () => ({ body: { items: [row("t3", "Rules", { role: "view", from: long as never })] } }),
        "POST /api/v1/questions/q_1/answer": () => ({
          status: 403,
          body: { error: { kind: "forbidden", message: "only Long can attach this", reason: "owner_only" } },
        }),
      }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Attach an artifact" }));
    fireEvent.click(await screen.findByRole("button", { name: "Rules" }));
    fireEvent.click(screen.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(screen.getByRole("button", { name: /^Send/ }));
    expect((await screen.findByRole("alert")).textContent).toContain("Only Long can attach this");
    fireEvent.click(screen.getByRole("button", { name: "Remove Rules" }));
    expect(screen.queryByText(/Every agent on/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")[1]?.body).not.toHaveProperty("artifacts");
  });

  it("comes off again, and the focus goes to the next one, then to Attach", async () => {
    words.keep(
      HOME,
      "answer",
      "q_1",
      JSON.stringify({ artifacts: JSON.stringify(["Price list", "Rules"].map((title) => ({ id: title, title }))) }),
    );
    openArtifact(threadView("t1", { questions: [question("q_1")] }), shared("owner"));
    fireEvent.click(await screen.findByRole("button", { name: "Remove Price list" }));
    const last = screen.getByRole("button", { name: "Remove Rules" });
    expect(document.activeElement).toBe(last);
    fireEvent.click(last);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Attach files" }));
  });

  it("says what a search found", async () => {
    openArtifact(
      threadView("t1", { questions: [question("q_1")] }),
      shared("owner", {
        "GET /api/v1/library": ({ url }) => ({ body: { items: url.includes("q=zzz") ? [] : items } }),
      }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Attach an artifact" }));
    const dialog = within(await screen.findByRole("dialog", { name: "Attach an artifact" }));
    const said = dialog.getByRole("status");
    await dialog.findByRole("button", { name: "Price list" });
    expect(said.textContent).toMatch(/^\d+ artifacts?$/);
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      fireEvent.change(dialog.getByRole("searchbox"), { target: { value: "zzz" } });
      await act(() => vi.advanceTimersByTimeAsync(250));
      await waitFor(() => expect(said.textContent).toBe("Nothing found"));
      expect(dialog.getByRole("status")).toBe(said);
    } finally {
      vi.useRealTimers();
    }
  });

  const kept = JSON.stringify([{ id: "t2", title: "Price list" }]);
  const cant = /Queued answers can't include an artifact/;

  it("holds back changes that would go with the queue, until it is removed", async () => {
    words.keep(HOME, "answer", "q_r.changes", JSON.stringify({ text: "See this", artifacts: kept }));
    words.keep(HOME, "answer", "p_1.comments", JSON.stringify({ list: JSON.stringify([{ id: "c_1", text: "Fix the legend" }]) }));
    const { f } = openArtifact(
      threadView("t1", { questions: [question("q_r", { review: true, choices: undefined })] }),
      shared("owner", { "POST /api/v1/threads/t1/answers": () => ({ body: { send_id: "s", replies: [], open: 0, replayed: false } }) }),
    );
    await screen.findByRole("button", { name: "Shared with 1" });
    const press = await screen.findByRole("button", { name: /^Request changes/ });
    await waitFor(() => expect((press as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(press);
    const dialog = await screen.findByRole("dialog", { name: "What should change?" });
    expect(within(dialog).getByText("Price list")).toBeTruthy();
    expect(within(dialog).getByText(cant)).toBeTruthy();
    expect(within(dialog).queryByRole("button", { name: "Attach an artifact" })).toBeNull();
    const send = within(dialog).getByRole("button", { name: "Send" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.keyDown(within(dialog).getByRole("textbox"), { key: "Enter", ctrlKey: true });
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove Price list" }));
    expect(within(dialog).queryByText(cant)).toBeNull();
    expect(f.of("POST", "/api/v1/threads/t1/answers")).toEqual([]);
    fireEvent.click(send);
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/answers")).toHaveLength(1));
  });

  it("holds back a comment for the queue that was begun with one", async () => {
    words.keep(HOME, "answer", "p_1.comment", JSON.stringify({ text: "See this", artifacts: kept }));
    openArtifact(threadView("t1", { questions: [question("q_r", { review: true, choices: undefined })] }), shared("owner"));
    await screen.findByRole("button", { name: "Shared with 1" });
    fireEvent.click(await screen.findByRole("button", { name: "Add a comment" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(cant)).toBeTruthy();
    expect((within(dialog).getByRole("button", { name: "Add to queue" }) as HTMLButtonElement).disabled).toBe(true);
    expect(words.read(HOME, "answer", "p_1.comment")).toContain("Price list");
  });

  it("goes with a comment too, and is not offered to who can only view", async () => {
    const { f } = openArtifact(
      threadView("t1"),
      shared("owner", {
        "GET /api/v1/library": () => ({ body: { items } }),
        "POST /api/v1/replies": () => ({ body: { reply: "r_9" } }),
      }),
    );
    await screen.findByRole("button", { name: "Shared with 1" });
    fireEvent.keyDown(document.body, { key: "c" });
    const dialog = await screen.findByRole("dialog", { name: "Comment" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Attach an artifact" }));
    fireEvent.click(await screen.findByRole("button", { name: "Price list" }));
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "See this" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ text: "See this", artifacts: ["t2"] }));
    cleanup();
    openArtifact(threadView("t1", { questions: [question("q_1")] }), shared("view"));
    await screen.findByRole("button", { name: /^Long's/ });
    expect(screen.queryByRole("button", { name: "Attach an artifact" })).toBeNull();
  });
});
