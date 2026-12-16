import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { navigate } from "../../../app/router.tsx";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import CanvasEditor from "../editor/CanvasEditor.tsx";
import { requestUpload } from "../upload/uploadRequests.ts";
import { UploadHost } from "../upload/UploadHost.tsx";
import { machines, ownView } from "./setup.tsx";

const ok = () => ({ body: {} });
const noNewFiles = () => ({ body: { uploads: [], existing: [] } });

afterEach(() => vi.useRealTimers());

function host(routes: Routes = {}) {
  const made = makeServices({ "GET /v1/machines": () => ({ body: machines }), "POST /v1/uploads": noNewFiles, ...routes });
  renderWith(<UploadHost />, made.services);
  return made;
}

describe("uploads", () => {
  it("leaves out secrets, uploads the rest as one artifact, sets who can read it, and opens it", async () => {
    const { f } = host({
      "POST /v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
      "POST /v1/artifacts/t_9/access": ok,
    });
    act(() =>
      requestUpload([
        new File(["a,b"], "refunds.csv", { type: "text/csv" }),
        new File(["notes"], "notes.md", { type: "text/markdown" }),
        new File(["KEY=1"], ".env", { type: "text/plain" }),
      ]),
    );
    const dialog = await screen.findByRole("dialog", { name: "Uploading 3 files" });
    expect(within(dialog).getByText(/Looks like a secret \(\.env\)/)).toBeTruthy();
    const name = within(dialog).getByRole("textbox") as HTMLInputElement;
    expect(name.value).toBe("refunds.csv and 1 more");
    fireEvent.click(await within(dialog).findByRole("radio", { name: "Agents on vm0" }));
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_9"));
    const body = f.of("POST", "/v1/artifacts/uploads")[0]?.body as { title: string; files: { name: string }[]; retry_id: string };
    expect(body.title).toBe("refunds.csv and 1 more");
    expect(body.files.map((x) => x.name)).toEqual(["refunds.csv", "notes.md"]);
    expect(body.retry_id).toMatch(/^web-/);
    expect(f.of("POST", "/v1/artifacts/t_9/access")[0]?.body).toEqual({ rule: "machine", machine_id: "m_1", hidden: false });
  });

  it("takes pasted files", async () => {
    host();
    const paste = new Event("paste") as ClipboardEvent;
    Object.defineProperty(paste, "clipboardData", { value: { files: [new File(["x"], "shot.txt", { type: "text/plain" })] } });
    act(() => void window.dispatchEvent(paste));
    expect(await screen.findByRole("dialog", { name: "Uploading 1 file" })).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("closes when nothing can be uploaded", async () => {
    const { f } = host();
    act(() => requestUpload([new File(["k"], "id_rsa", { type: "" })]));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Nothing here can be uploaded.")).toBeTruthy();
    const closers = within(dialog).getAllByRole("button", { name: "Close" });
    fireEvent.click(closers[closers.length - 1]!);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", "/v1/uploads")).toHaveLength(0);
  });
});

describe("the canvas editor", () => {
  it("starts empty, saves a private draft as you type, and publishes it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { services, f } = makeServices({
      "POST /v1/drafts": () => ({ body: { id: "d_1", updated_at: 1 } }),
      "POST /v1/drafts/d_1/publish": () => ({ body: { artifact_id: "t_5", post_id: "p", version: 1 } }),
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
    expect(f.of("POST", "/v1/drafts")[0]?.body).toEqual({ title: "", body: "make it **bold**", files: [] });
    expect(screen.getByText(/Draft saved/)).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "Preview" }));
    expect(screen.getByText("bold").tagName).toBe("STRONG");
    fireEvent.click(publish);
    await waitFor(() => expect(location.pathname).toBe("/a/t_5"));
    expect(f.of("POST", "/v1/drafts")[1]?.body).toEqual({ id: "d_1", title: "Untitled canvas", body: "make it **bold**", files: [] });
  });

  it("edits a published canvas from its Markdown, and discards the draft", async () => {
    const view = ownView("canvas");
    view.posts[0] = { ...view.posts[0]!, summary: "# Rules", attachments: [] };
    navigate("/a/t1/edit");
    const { services, f } = makeServices({
      "GET /v1/drafts": () => ({ body: { drafts: [] } }),
      "GET /v1/threads/t1": () => ({ body: view }),
      "POST /v1/drafts": () => ({ body: { id: "d_2", updated_at: 1 } }),
      "DELETE /v1/drafts/d_2": ok,
    });
    renderWith(<CanvasEditor id="t1" />, services);
    expect(await screen.findByDisplayValue("# Rules")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("Copy rules");
    fireEvent.click(screen.getByRole("button", { name: "Heading" }));
    await waitFor(() => expect(f.of("POST", "/v1/drafts")[0]?.body).toMatchObject({ artifact_id: "t1", body: "## # Rules" }));
    fireEvent.click(await screen.findByRole("button", { name: "Discard draft" }));
    await waitFor(() => expect(f.of("DELETE", "/v1/drafts/d_2")).toHaveLength(1));
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
  });

  it("picks up your saved draft of a canvas", async () => {
    const { services } = makeServices({
      "GET /v1/drafts": () => ({ body: { drafts: [{ id: "d_3", artifact_id: "t1", title: "Rules", updated_at: 1 }] } }),
      "GET /v1/drafts/d_3": () => ({
        body: { id: "d_3", artifact_id: "t1", title: "Rules", body: "draft text", files: [], created_at: 0, updated_at: 1 },
      }),
    });
    renderWith(<CanvasEditor id="t1" />, services);
    expect(await screen.findByDisplayValue("draft text")).toBeTruthy();
    expect(screen.getByText(/Draft restored/)).toBeTruthy();
  });

  it("saves what you just typed when you leave with Cancel", async () => {
    const { services, f } = makeServices({ "POST /v1/drafts": () => ({ body: { id: "d_5", updated_at: 1 } }) });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "Quick note" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("POST", "/v1/drafts")[0]?.body).toMatchObject({ title: "Quick note" });
  });

  it("goes back to a new canvas you left as a draft", async () => {
    const { services } = makeServices({
      "GET /v1/drafts/d_4": () => ({
        body: { id: "d_4", title: "Launch notes", body: "first lines", files: [], created_at: 0, updated_at: 1 },
      }),
    });
    renderWith(<CanvasEditor draftId="d_4" />, services);
    expect(await screen.findByDisplayValue("first lines")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("Launch notes");
  });

  it("flushes a pending change when the editor unmounts for navigation", async () => {
    const { services, f } = makeServices({ "POST /v1/drafts": () => ({ body: { id: "d_6", updated_at: 1 } }) });
    const view = renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "do not lose me" } });
    view.unmount();
    await waitFor(() => expect(f.of("POST", "/v1/drafts")[0]?.body).toMatchObject({ body: "do not lose me" }));
  });

  it("serializes saves and saves the newest change after the one in flight", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    let calls = 0;
    const { services, f } = makeServices({
      "POST /v1/drafts": async () => {
        calls += 1;
        if (calls === 1) await gate;
        return { body: { id: "d_7", updated_at: 1 } };
      },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "first" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/v1/drafts")).toHaveLength(1);
    expect(f.of("POST", "/v1/drafts")[0]?.body).not.toHaveProperty("id");
    expect(screen.getByText("Saving…")).toBeTruthy();
    // A second change while the create is still in flight waits for its id instead of creating another draft.
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "second" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/v1/drafts")).toHaveLength(1);
    await act(async () => {
      release();
      await Promise.resolve();
    });
    await waitFor(() => expect(f.of("POST", "/v1/drafts")).toHaveLength(2));
    expect(f.of("POST", "/v1/drafts")[1]?.body).toMatchObject({ id: "d_7", body: "second" });
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
  });

  it("keeps the text when saving fails and retries from the status line", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let n = 0;
    const { services, f } = makeServices({
      "POST /v1/drafts": () => {
        n += 1;
        return n === 1
          ? { status: 500, body: { error: { kind: "internal", message: "disk full" } } }
          : { body: { id: "d_8", updated_at: 1 } };
      },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Body" }), { target: { value: "keep me" } });
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(await screen.findByText("disk full")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toContain("Not saved — retry");
    fireEvent.click(screen.getByRole("button", { name: "retry" }));
    await waitFor(() => expect(f.of("POST", "/v1/drafts")).toHaveLength(2));
    expect(f.of("POST", "/v1/drafts")[1]?.body).toMatchObject({ body: "keep me" });
    await waitFor(() => expect(screen.getByText(/Draft saved/)).toBeTruthy());
  });

  it("stays in the editor when Cancel cannot save", async () => {
    navigate("/new");
    let n = 0;
    const { services, f } = makeServices({
      "POST /v1/drafts": () => {
        n += 1;
        return n === 1
          ? { status: 500, body: { error: { kind: "internal", message: "offline" } } }
          : { body: { id: "d_9", updated_at: 1 } };
      },
    });
    renderWith(<CanvasEditor />, services);
    await waitFor(() => expect(screen.getByText(/Private draft/)).toBeTruthy());
    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "Keep" } });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(await screen.findByText("offline")).toBeTruthy();
    expect(location.pathname).toBe("/new");
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("POST", "/v1/drafts")).toHaveLength(2);
  });
});
