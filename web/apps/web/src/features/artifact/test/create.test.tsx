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
  it("leaves out secrets, creates the upload with who can read it, and opens it", async () => {
    const { f } = host({
      "POST /v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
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
    expect(within(dialog).getByText("Who can read them")).toBeTruthy();
    fireEvent.click(await within(dialog).findByRole("radio", { name: "Agents on vm0" }));
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_9"));
    const body = f.of("POST", "/v1/artifacts/uploads")[0]?.body as {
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
    expect(f.of("POST", "/v1/artifacts/t_9/access")).toHaveLength(0);
  });

  it("creates the upload as Only you in the upload call", async () => {
    const { f } = host({
      "POST /v1/artifacts/uploads": () => ({ body: { artifact_id: "t_10", post_id: "p", version: 1 } }),
    });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: "Uploading 1 file" });
    expect(within(dialog).getByRole("radio", { name: "Only you, for now" }).getAttribute("aria-checked")).toBe("true");
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_10"));
    const body = f.of("POST", "/v1/artifacts/uploads")[0]?.body as { rule: string; hidden: boolean };
    expect(body.rule).toBe("owner");
    expect(body.hidden).toBe(false);
    expect(f.of("POST", "/v1/artifacts/t_10/access")).toHaveLength(0);
  });

  it("applies the chosen audience and opens the upload when a retry conflicts", async () => {
    let attempts = 0;
    const { f } = host({
      "POST /v1/artifacts/uploads": () => {
        attempts++;
        if (attempts === 1) throw new Error("connection lost");
        return { status: 409, body: { error: { kind: "conflict", message: "already made with another audience", artifact_id: "t_7" } } };
      },
      "POST /v1/artifacts/t_7/access": ok,
    });
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: "Uploading 1 file" });
    const done = within(dialog).getByRole("button", { name: "Done" }) as HTMLButtonElement;
    await waitFor(() => expect(done.disabled).toBe(false));
    fireEvent.click(done);
    expect(await within(dialog).findByText(/Can't reach the Cadenza server/)).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("radio", { name: "All my agents" }));
    fireEvent.click(done);
    await waitFor(() => expect(location.pathname).toBe("/a/t_7"));
    const posts = f.of("POST", "/v1/artifacts/uploads");
    expect(posts).toHaveLength(2);
    expect((posts[1]?.body as { retry_id: string }).retry_id).toBe((posts[0]?.body as { retry_id: string }).retry_id);
    expect(f.of("POST", "/v1/artifacts/t_7/access")[0]?.body).toEqual({ rule: "agents", hidden: false });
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
});
