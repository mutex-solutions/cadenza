import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useDraftsVersion } from "../../../app/drafts.ts";
import { navigate } from "../../../app/router.tsx";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import CanvasEditor from "../editor/CanvasEditor.tsx";
import { saveUnsavedDrafts } from "../editor/saveUnsavedDrafts.ts";
import { forgetUnsavedDrafts } from "../editor/unsavedDrafts.ts";
import { requestUpload } from "../upload/uploadRequests.ts";
import { uploadDialogTitle } from "../upload/UploadDialog.tsx";
import { UploadHost } from "../upload/UploadHost.tsx";
import { machines, ownView } from "./setup.tsx";

const ok = () => ({ body: {} });
const noDrafts = { "GET /api/v1/drafts": () => ({ body: { drafts: [], revisions: true } }) };
const noNewFiles = () => ({ body: { uploads: [], existing: [] } });

afterEach(() => {
  vi.useRealTimers();
  forgetUnsavedDrafts();
});

function host(routes: Routes = {}) {
  const made = makeServices({ "GET /api/v1/machines": () => ({ body: machines }), "POST /api/v1/uploads": noNewFiles, ...routes });
  renderWith(<UploadHost />, made.services);
  return made;
}

describe("uploads", () => {
  it("leaves out secrets, creates the upload with who can read it, and opens it", async () => {
    const { f } = host({
      "POST /api/v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
    });
    act(() =>
      requestUpload([
        new File(["a,b"], "refunds.csv", { type: "text/csv" }),
        new File(["notes"], "notes.md", { type: "text/markdown" }),
        new File(["KEY=1"], ".env", { type: "text/plain" }),
      ]),
    );
    const dialog = await screen.findByRole("dialog", { name: /^Upload/ });
    expect(within(dialog).getByText(/Looks like a secret \(\.env\)/)).toBeTruthy();
    const name = within(dialog).getByRole("textbox") as HTMLInputElement;
    expect(name.value).toBe("refunds.csv and 1 more");
    expect(within(dialog).getByText("Who can read them")).toBeTruthy();
    fireEvent.click(await within(dialog).findByRole("radio", { name: "Agents on vm0" }));
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    expect(screen.getByRole("dialog", { name: "Upload 2 of 3 files" })).toBe(dialog);
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(0);
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_9"));
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(1);
    const body = f.of("POST", "/api/v1/artifacts/uploads")[0]?.body as {
      title: string;
      files: { name: string }[];
      retry_id: string;
      rule: string;
      machine_id?: string;
      hidden: boolean;
    };
    expect(body.title).toBe("refunds.csv and 1 more");
    expect(body.files.map((x) => x.name)).toEqual(["refunds.csv", "notes.md"]);
    expect(body.retry_id).toMatch(/^web-/);
    expect(body.rule).toBe("machine");
    expect(body.machine_id).toBe("m_1");
    expect(body.hidden).toBe(false);
    expect(f.of("POST", "/api/v1/artifacts/t_9/access")).toHaveLength(0);
  });

  it("creates the upload as Only you in the upload call", async () => {
    const { f } = host({
      "POST /api/v1/artifacts/uploads": () => ({ body: { artifact_id: "t_10", post_id: "p", version: 1 } }),
    });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: /^Upload(ing)? 1 file$/ });
    expect(within(dialog).getByRole("radio", { name: "Only you" }).getAttribute("aria-checked")).toBe("true");
    // One file gets a name of its own too.
    const name = within(dialog).getByRole("textbox", { name: "Name" }) as HTMLInputElement;
    expect(name.value).toBe("plan.pdf");
    fireEvent.change(name, { target: { value: "Launch plan" } });
    expect(within(dialog).queryByText(/become one upload/)).toBeNull();
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_10"));
    const body = f.of("POST", "/api/v1/artifacts/uploads")[0]?.body as { title: string; rule: string; hidden: boolean };
    expect(body.title).toBe("Launch plan");
    expect(body.rule).toBe("owner");
    // Agents do not see its title either.
    expect(body.hidden).toBe(true);
    expect(f.of("POST", "/api/v1/artifacts/t_10/access")).toHaveLength(0);
  });

  it("applies the chosen audience and opens the upload when a retry conflicts", async () => {
    let attempts = 0;
    const { f } = host({
      "POST /api/v1/artifacts/uploads": () => {
        attempts++;
        if (attempts === 1) throw new Error("connection lost");
        return { status: 409, body: { error: { kind: "conflict", message: "already made with another audience", artifact_id: "t_7" } } };
      },
      "POST /api/v1/artifacts/t_7/access": ok,
    });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: /^Upload(ing)? 1 file$/ });
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    expect(await within(dialog).findByText(/may have gone through/)).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("radio", { name: "All my agents" }));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_7"));
    const posts = f.of("POST", "/api/v1/artifacts/uploads");
    expect(posts).toHaveLength(2);
    expect((posts[1]?.body as { retry_id: string }).retry_id).toBe((posts[0]?.body as { retry_id: string }).retry_id);
    expect(f.of("POST", "/api/v1/artifacts/t_7/access")[0]?.body).toEqual({ rule: "agents", hidden: false });
  });

  it("sends nothing until Done, so closing the dialog uploads nothing", async () => {
    const { f } = host();
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: "Upload 1 file" });
    await within(dialog).findByRole("radio", { name: "Agents on vm0" });
    expect(within(dialog).getByText("1 B")).toBeTruthy();
    const closers = within(dialog).getAllByRole("button", { name: "Close" });
    fireEvent.click(closers[0]!);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/artifacts/uploads")).toHaveLength(0);
  });

  it("does not send the files again when only creating the upload failed", async () => {
    let attempts = 0;
    const { f } = host({
      "POST /api/v1/artifacts/uploads": () => {
        attempts++;
        if (attempts === 1) throw new Error("connection lost");
        return { body: { artifact_id: "t_11", post_id: "p", version: 1 } };
      },
    });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: "Upload 1 file" });
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    fireEvent.click(done);
    expect(await within(dialog).findByText(/may have gone through/)).toBeTruthy();
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_11"));
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(1);
  });

  it("says that it uploads until the upload is there, also once the file itself has arrived", async () => {
    const { resolve, promise } = Promise.withResolvers<void>();
    host({ "POST /api/v1/artifacts/uploads": () => promise.then(() => ({ body: { artifact_id: "t_12", post_id: "p", version: 1 } })) });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    fireEvent.click(await screen.findByRole("button", { name: "Done" }));
    await screen.findByText(/· uploaded$/);
    expect(screen.getByRole("dialog", { name: "Uploading 1 file" })).toBeTruthy();
    resolve();
    await waitFor(() => expect(location.pathname).toBe("/a/t_12"));
  });

  it("takes pasted files", async () => {
    host();
    const paste = new Event("paste") as ClipboardEvent;
    Object.defineProperty(paste, "clipboardData", { value: { files: [new File(["x"], "shot.txt", { type: "text/plain" })] } });
    act(() => void window.dispatchEvent(paste));
    expect(await screen.findByRole("dialog", { name: /^Upload(ing)? 1 file$/ })).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Name" }) as HTMLInputElement).value).toBe("shot.txt");
  });

  it("closes when nothing can be uploaded", async () => {
    const { f } = host();
    act(() => requestUpload([new File(["k"], "id_rsa", { type: "" })]));
    const dialog = await screen.findByRole("dialog", { name: "Can't upload this file" });
    expect(within(dialog).getByText("Nothing here can be uploaded.")).toBeTruthy();
    const closers = within(dialog).getAllByRole("button", { name: "Close" });
    fireEvent.click(closers[closers.length - 1]!);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", "/api/v1/uploads")).toHaveLength(0);
  });
});

describe("the upload dialog's title", () => {
  it("says how the upload went", () => {
    expect(uploadDialogTitle(2, 2, false, false)).toBe("Upload 2 files");
    expect(uploadDialogTitle(2, 2, true, false)).toBe("Uploading 2 files");
    expect(uploadDialogTitle(3, 2, false, false)).toBe("Upload 2 of 3 files");
    expect(uploadDialogTitle(1, 1, false, true)).toBe("Upload failed");
    expect(uploadDialogTitle(2, 0, false, false)).toBe("Can't upload these files");
  });
});

describe("the canvas editor", () => {
  it("starts empty, saves a private draft as you type, and publishes it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { services, f } = makeServices({
      "POST /api/v1/drafts": () => ({ body: { id: "d_1", updated_at: 1, revision: 1 } }),
      "POST /api/v1/drafts/d_1/publish": () => ({ body: { artifact_id: "t_5", post_id: "p", version: 1 } }),
    });
    renderWith(<CanvasEditor />, services);
    const publish = screen.getByRole("button", { name: "Publish" }) as HTMLButtonElement;
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    expect(publish.disabled).toBe(true);
    expect(document.activeElement).toBe(screen.getByRole("textbox", { name: "Title" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "make it bold" } });
    const body = screen.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement;
    body.setSelectionRange(8, 12);
    fireEvent.click(screen.getByRole("button", { name: "Bold" }));
    expect(body.value).toBe("make it **bold**");
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/api/v1/drafts")[0]?.body).toEqual({
      new_id: expect.stringMatching(/^d_/),
      title: "",
      body: "make it **bold**",
      files: [],
      revision: 0,
    });
    expect(screen.getByText(/Draft saved/)).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "Preview" }));
    expect(screen.getByText("bold").tagName).toBe("STRONG");
    fireEvent.click(publish);
    await waitFor(() => expect(location.pathname).toBe("/a/t_5"));
    expect(f.of("POST", "/api/v1/drafts")[1]?.body).toEqual({
      id: "d_1",
      title: "Untitled note",
      body: "make it **bold**",
      files: [],
      revision: 1,
    });
  });

  it("edits a published canvas from its Markdown, and discards the draft", async () => {
    const view = ownView("canvas");
    view.posts[0] = { ...view.posts[0]!, summary: "# Rules", attachments: [] };
    navigate("/a/t1/edit");
    const { services, f } = makeServices({
      ...noDrafts,
      "GET /api/v1/drafts/d_2": () => ({ body: { id: "d_2", title: "Copy rules", body: "## # Rules", files: [], revision: 1 } }),
      "GET /api/v1/threads/t1": () => ({ body: view }),
      "POST /api/v1/drafts": () => ({ body: { id: "d_2", updated_at: 1, revision: 1 } }),
      "DELETE /api/v1/drafts/d_2": ok,
    });
    const toast = vi.spyOn(services.toaster, "show");
    renderWith(<CanvasEditor id="t1" />, services);
    expect(await screen.findByDisplayValue("# Rules")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("Copy rules");
    fireEvent.click(screen.getByRole("button", { name: "Heading" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")[0]?.body).toMatchObject({ artifact_id: "t1", body: "## # Rules" }));
    fireEvent.click(await screen.findByRole("button", { name: "Discard draft" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/drafts/d_2")).toHaveLength(1));
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    expect(toast).toHaveBeenCalledWith("Draft discarded", expect.any(Function));
  });

  it("Undo after Discard draft saves the text again, up to the last letter, as a draft of the same note", async () => {
    navigate("/a/t1/edit");
    const { services, f } = makeServices({
      ...noDrafts,
      "GET /api/v1/drafts/d_2": () => ({ body: { id: "d_2", title: "Copy rules", body: "one", files: [], revision: 1 } }),
      "GET /api/v1/threads/t1": () => ({ body: ownView("canvas") }),
      "POST /api/v1/drafts": () => ({ body: { id: "d_2", updated_at: 1, revision: 1 } }),
      "DELETE /api/v1/drafts/d_2": ok,
    });
    const view = renderWith(<CanvasEditor id="t1" />, services);
    const body = await screen.findByRole("textbox", { name: "Body" });
    fireEvent.change(body, { target: { value: "one" } });
    const discard = await screen.findByRole("button", { name: "Discard draft" });
    fireEvent.change(body, { target: { value: "one and the last letters" } });
    fireEvent.click(discard);
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    view.unmount();
    const before = f.of("POST", "/api/v1/drafts").length;
    act(() => void services.toaster.undo());
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("“Copy rules” is back"));
    const stop = saveUnsavedDrafts(services);
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts").length).toBe(before + 1));
    stop();
    expect(f.of("POST", "/api/v1/drafts").at(-1)?.body).toMatchObject({ artifact_id: "t1", body: "one and the last letters", revision: 0 });
  });

  it("says how many agent sessions can read it, and nothing on a server that can't say", async () => {
    let count: number | undefined = 3;
    const { services } = makeServices({
      "GET /api/v1/access": () => ({ body: { level: 4, new_readers: count } }),
      "GET /api/v1/artifacts/t1/access": () => ({ body: { readers: 1 } }),
      "GET /api/v1/threads/t1": () => ({ body: ownView("canvas") }),
    });
    const fresh = renderWith(<CanvasEditor />, services);
    expect(await screen.findByText("Readable by 3 agent sessions once you publish. Don't paste secrets here.")).toBeTruthy();
    fresh.unmount();
    const shared = renderWith(<CanvasEditor id="t1" />, services);
    expect(await screen.findByText(/Readable by 1 agent session once/)).toBeTruthy();
    shared.unmount();
    count = 0;
    const none = renderWith(<CanvasEditor />, services);
    expect(await screen.findByText("Readable by 0 agent sessions once you publish.")).toBeTruthy();
    none.unmount();
    count = undefined;
    renderWith(<CanvasEditor />, services);
    await screen.findByText(/Agents see it only after you publish/);
    expect(screen.queryByText(/Readable by/)).toBeNull();
  });

  it("counts the readers again before publishing, and asks once more when there are more", async () => {
    let count = 0;
    const { services, f } = makeServices({
      "GET /api/v1/access": () => ({ body: { level: 4, new_readers: count } }),
      "POST /api/v1/drafts": () => ({ body: { id: "d_6", updated_at: 1, revision: 1 } }),
      "POST /api/v1/drafts/d_6/publish": () => ({ body: { artifact_id: "t9", post_id: "p", version: 1 } }),
    });
    renderWith(<CanvasEditor />, services);
    expect(await screen.findByText("Readable by 0 agent sessions once you publish.")).toBeTruthy();
    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "Plan" } });
    count = 2;
    fireEvent.click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByText(/2 agent sessions can read this now, not 0\. Press Publish again to continue\./)).toBeTruthy();
    expect(screen.getByText(/Readable by 2 agent sessions/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/drafts/d_6/publish")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Publish" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t9"));
  });

  it("leaves focus on the tab picked while the draft loads", async () => {
    let answer: (() => void) | undefined;
    const { services } = makeServices({
      "GET /api/v1/drafts": () => new Promise((ok) => (answer = () => ok(noDrafts["GET /api/v1/drafts"]()))),
      "GET /api/v1/threads/t1": () => ({ body: ownView("canvas") }),
    });
    renderWith(<CanvasEditor id="t1" />, services);
    const title = screen.getByRole<HTMLInputElement>("textbox", { name: "Title" });
    const write = screen.getByRole("tab", { name: "Write" });
    act(() => write.focus());
    fireEvent.keyDown(write, { key: "ArrowRight" });
    await waitFor(() => expect(answer).toBeTruthy());
    expect(title.disabled).toBe(true);
    answer!();
    await waitFor(() => expect(title.disabled).toBe(false));
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Preview" }));
  });

  it("picks up your saved draft of a canvas", async () => {
    const { services } = makeServices({
      "GET /api/v1/drafts": () => ({ body: { drafts: [{ id: "d_3", artifact_id: "t1", title: "Rules", updated_at: 1 }] } }),
      "GET /api/v1/drafts/d_3": () => ({
        body: { id: "d_3", artifact_id: "t1", title: "Rules", body: "draft text", files: [], created_at: 0, updated_at: 1 },
      }),
    });
    renderWith(<CanvasEditor id="t1" />, services);
    expect(await screen.findByDisplayValue("draft text")).toBeTruthy();
    expect(screen.getByText(/Draft restored/)).toBeTruthy();
  });

  it("saves what you just typed when you leave with Cancel", async () => {
    const { services, f } = makeServices({ "POST /api/v1/drafts": () => ({ body: { id: "d_5", updated_at: 1, revision: 1 } }) });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "Quick note" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("POST", "/api/v1/drafts")[0]?.body).toMatchObject({ title: "Quick note" });
  });

  it("goes back to a new canvas you left as a draft", async () => {
    const { services } = makeServices({
      "GET /api/v1/drafts/d_4": () => ({
        body: { id: "d_4", title: "Launch notes", body: "first lines", files: [], created_at: 0, updated_at: 1 },
      }),
    });
    renderWith(<CanvasEditor draftId="d_4" />, services);
    expect(await screen.findByDisplayValue("first lines")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("Launch notes");
  });

  it("never saves into the account of someone who signed in since", async () => {
    const { services, f } = makeServices({ "POST /api/v1/drafts": () => ({ body: { draft_id: "d1", updated_at: 1 } }) });
    const view = renderWith(<CanvasEditor />, services);
    fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), { target: { value: "Ana's plan" } });
    forgetUnsavedDrafts();
    await act(async () => view.unmount());
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(0);
    renderWith(<CanvasEditor />, services);
    expect(((await screen.findByRole("textbox", { name: "Title" })) as HTMLInputElement).value).toBe("");
  });

  it("flushes a pending change when the editor unmounts for navigation", async () => {
    const { services, f } = makeServices({ "POST /api/v1/drafts": () => ({ body: { id: "d_6", updated_at: 1, revision: 1 } }) });
    const view = renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "do not lose me" } });
    view.unmount();
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")[0]?.body).toMatchObject({ body: "do not lose me" }));
  });

  it("serializes saves and saves the newest change after the one in flight", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    let calls = 0;
    const { services, f } = makeServices({
      "POST /api/v1/drafts": async () => {
        calls += 1;
        if (calls === 1) await gate;
        return { body: { id: "d_7", updated_at: 1, revision: 1 } };
      },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "first" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    expect(f.of("POST", "/api/v1/drafts")[0]?.body).not.toHaveProperty("id");
    expect(screen.getByText("Saving…")).toBeTruthy();
    // A second change while the create is still in flight waits for its id instead of creating another draft.
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "second" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    await act(async () => {
      release();
      await Promise.resolve();
    });
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/drafts")[1]?.body).toMatchObject({ id: "d_7", body: "second" });
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
  });

  it("keeps the text when saving fails and retries from the status line", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let n = 0;
    const { services, f } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": () => {
        n += 1;
        return n === 1
          ? { status: 500, body: { error: { kind: "internal", message: "disk full" } } }
          : { body: { id: "d_8", updated_at: 1, revision: 1 } };
      },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "keep me" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(await screen.findByText("Disk full.")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toContain("Not saved. Try again");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/drafts")[1]?.body).toMatchObject({ body: "keep me" });
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
  });

  it("says how much too long a title is, and saves once it is shorter", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { services } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": ({ body }) =>
        (body as { title: string }).title.length > 200
          ? { status: 400, body: { error: { kind: "invalid", message: "title is too long (203 characters; the limit is 200)" } } }
          : { body: { id: "d_8", updated_at: 1, revision: 1 } },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    const title = screen.getByRole("textbox", { name: "Title" });
    fireEvent.change(title, { target: { value: "a".repeat(203) } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(await screen.findByText("The title has 203 of 200 characters. Shorten it by 3.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
    fireEvent.change(title, { target: { value: "Plan" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
  });

  it("leaves when Cancel cannot save, and has the text when the editor reopens", async () => {
    navigate("/new");
    let down = true;
    const { services, f } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": () =>
        down
          ? { status: 500, body: { error: { kind: "internal", message: "offline" } } }
          : { body: { id: "d_9", updated_at: 1, revision: 1 } },
    });
    const first = renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "Keep" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    first.unmount();
    await waitFor(() => expect(services.toaster.getState()?.text).toMatch(/not saved/i));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(2);
    renderWith(<CanvasEditor />, services);
    expect(await screen.findByDisplayValue("Keep")).toBeTruthy();
    down = false;
    fireEvent.click(await screen.findByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
    services.toaster.dismiss();
  });

  it("saves itself again after a pause when the server failed", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let down = true;
    const { services, f } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": () =>
        down
          ? { status: 503, body: { error: { kind: "unavailable", message: "down" } } }
          : { body: { id: "d_11", updated_at: 1, revision: 1 } },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "keep me" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(await screen.findByText("Not saved", { exact: false })).toBeTruthy();
    const kept = () => Object.values({ ...localStorage }).filter((v) => String(v).includes("keep me"));
    expect(kept()).toHaveLength(1);
    down = false;
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(2);
    expect(kept()).toEqual([]);
  });

  it("saves what is typed on only once a server that takes no more saves for a while takes them again", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let limited = true;
    const { services, f } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": () =>
        limited
          ? { status: 429, body: { error: { kind: "rate_limited", message: "too many attempts", retry_after: 42 } } }
          : { body: { id: "d_11", updated_at: 1, revision: 1 } },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    const typeOn = async (value: string, ms: number) => {
      fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value } });
      await act(() => vi.advanceTimersByTimeAsync(ms));
    };
    await typeOn("one", 1000);
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    limited = false;
    await typeOn("one two", 15_000);
    await typeOn("one two three", 15_000);
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    await act(() => vi.advanceTimersByTimeAsync(13_000));
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
    const saves = f.of("POST", "/api/v1/drafts");
    expect(saves).toHaveLength(2);
    expect(saves[1]?.body).toMatchObject({ body: "one two three" });
  });

  it("puts text whose save is still on its way in the browser's storage", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { services } = makeServices({ ...noDrafts, "POST /api/v1/drafts": () => new Promise<never>(() => undefined) });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "on its way" } });
    await act(() => vi.advanceTimersByTimeAsync(2100));
    expect(Object.values({ ...localStorage }).join()).toContain("on its way");
  });

  it("keeps a failed save from navigation, and saves it when the editor reopens", async () => {
    let n = 0;
    const { services, f } = makeServices({
      ...noDrafts,
      "POST /api/v1/drafts": () => {
        n += 1;
        return n === 1
          ? { status: 500, body: { error: { kind: "internal", message: "offline" } } }
          : { body: { id: "d_10", updated_at: 1, revision: 1 } };
      },
    });
    const first = renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "text to recover" } });
    first.unmount();
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(services.toaster.getState()?.text).toMatch(/not saved/i);

    renderWith(<CanvasEditor />, services);
    expect(await screen.findByDisplayValue("text to recover")).toBeTruthy();
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/drafts")[1]?.body).toMatchObject({ body: "text to recover" });
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
    services.toaster.dismiss();
  });

  it("disables editing until a failed initial load succeeds and retries the load", async () => {
    let fail = true;
    const { services, f } = makeServices({
      "GET /api/v1/drafts/d_12": () =>
        fail
          ? { status: 500, body: { error: { kind: "internal", message: "load failed" } } }
          : { body: { id: "d_12", title: "Saved title", body: "Saved body", files: [], created_at: 0, updated_at: 1 } },
    });
    renderWith(<CanvasEditor draftId="d_12" />, services);
    expect(await screen.findByText("Load failed.")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toContain("Couldn't load the draft.");
    const title = screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement;
    const body = screen.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement;
    expect(title.disabled).toBe(true);
    expect(body.disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Publish" }) as HTMLButtonElement).disabled).toBe(true);
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(0);

    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByDisplayValue("Saved title")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).disabled).toBe(false);
    expect((screen.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement).disabled).toBe(false);
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(0);
  });

  it("opens by itself once the connection is back", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let down = true;
    const { services } = makeServices({
      "GET /api/v1/drafts/d_12": () => {
        if (down) throw new TypeError("Failed to fetch");
        return { body: { id: "d_12", title: "Saved title", body: "Saved body", files: [], created_at: 0, updated_at: 1 } };
      },
    });
    renderWith(<CanvasEditor draftId="d_12" />, services);
    await waitFor(() => expect(screen.getByRole("status").textContent).toContain("Couldn't load the draft."));
    down = false;
    await act(() => vi.advanceTimersByTimeAsync(2000));
    expect(await screen.findByDisplayValue("Saved title")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement).disabled).toBe(false);
  });

  it("locks editing while publishing so a later change cannot race the publish", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    navigate("/new");
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    let n = 0;
    const { services, f } = makeServices({
      "POST /api/v1/drafts": async () => {
        n += 1;
        if (n === 1) await gate;
        return { body: { id: "d_11", updated_at: 1, revision: 1 } };
      },
      "POST /api/v1/drafts/d_11/publish": () => ({ body: { artifact_id: "t_5", post_id: "p", version: 1 } }),
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "published text" } });
    fireEvent.click(screen.getByRole("button", { name: "Publish" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1));
    const title = screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement;
    const body = screen.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement;
    expect(title.disabled).toBe(true);
    expect(body.disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Cancel" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(body, { target: { value: "late edit" } });
    await act(async () => {
      release();
      await Promise.resolve();
    });
    await waitFor(() => expect(location.pathname).toBe("/a/t_5"));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    expect(f.of("POST", "/api/v1/drafts")[0]?.body).toMatchObject({ body: "published text" });
    expect(f.of("POST", "/api/v1/drafts/d_11/publish")).toHaveLength(1);
  });

  it("tells the library to refetch drafts after a draft is saved", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    function DraftVersion() {
      return <span data-testid="draft-version">{useDraftsVersion()}</span>;
    }
    const { services } = makeServices({ "POST /api/v1/drafts": () => ({ body: { id: "d_13", updated_at: 1, revision: 1 } }) });
    renderWith(
      <>
        <CanvasEditor />
        <DraftVersion />
      </>,
      services,
    );
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    const before = screen.getByTestId("draft-version").textContent;
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "saved" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    await waitFor(() => expect(screen.getByTestId("draft-version").textContent).not.toBe(before));
  });
});

it("text is in the browser's storage while the save made on leaving waits for its answer", async () => {
  let answer = () => {};
  const saved = { body: { id: "d_20", updated_at: 1, revision: 1 } };
  const { services, f } = makeServices({
    ...noDrafts,
    "POST /api/v1/drafts": () => new Promise((done) => (answer = () => done(saved))) as never,
  });
  const editor = renderWith(<CanvasEditor />, services);
  await screen.findByText(/Private draft/);
  fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "last line" } });
  editor.unmount();
  await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1));
  const kept = () => Object.values({ ...localStorage }).join();
  const asks = () => !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
  expect(kept()).toContain("last line");
  expect(asks()).toBe(true);
  await act(async () => answer());
  await waitFor(() => expect(kept()).not.toContain("last line"));
  await waitFor(() => expect(asks()).toBe(false));
});
