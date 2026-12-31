// Choosing who can read an upload when more than one CLI is paired.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { notesStartPref } from "../../../app/notePrefs.ts";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { UploadHost } from "./UploadHost.tsx";
import { requestUpload } from "./uploadRequests.ts";
import UploadDialog from "./UploadDialog.tsx";

vi.mock("../drawing/importDrawing.ts", () => ({ importDrawing: async () => ({ scene: { sha256: "s" } }) }));
afterEach(() => notesStartPref.set("owner"));

it("offers every paired CLI, and sends the one picked", async () => {
  const machine = (id: string, name: string) => ({ id, name, created_at: 0, last_seen_at: 0, sessions: 0 });
  const { services, f } = makeServices({
    "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "studio-mac"), machine("m_2", "vm2")] } }),
    "POST /api/v1/uploads": () => ({ body: { uploads: [], existing: [] } }),
    "POST /api/v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
  });
  renderWith(<UploadDialog files={[new File(["a"], "plan.pdf", { type: "application/pdf" })]} onClose={() => {}} />, services);
  await screen.findByRole("radio", { name: /Agents on vm2/ });
  const radios = within(screen.getByRole("radiogroup")).getAllByRole("radio");
  expect(radios.map((r) => r.textContent?.replace("✓", ""))).toEqual([
    "Only you",
    "Agents on studio-mac",
    "Agents on vm2",
    "All my agents",
  ]);
  fireEvent.click(radios[2]!);
  expect(radios.map((r) => r.getAttribute("aria-checked"))).toEqual(["false", "false", "true", "false"]);
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/uploads")).toHaveLength(1));
  expect(f.of("POST", "/api/v1/artifacts/uploads")[0]!.body).toMatchObject({ rule: "machine", machine_id: "m_2" });
});

it("offers an editable drawing for an Excalidraw file", async () => {
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
  });
  renderWith(<UploadDialog files={[new File(["{}"], "flow.excalidraw")]} onClose={() => {}} />, services);
  await screen.findByText("flow.excalidraw");
  // The choice comes with what the server says it can do.
  expect(await screen.findByLabelText("Add as a drawing you can edit")).toBeTruthy();
  expect(screen.queryByText("It gets versions, like your notes.")).toBeTruthy();
});

// What each choice says, and what is stored for it: "New notes" in Settings is about notes and changes none of it.
describe.each(["owner", "level"] as const)("with New notes on %s", (start) => {
  it.each([
    ["Only you", "plan.pdf", "uploads", { rule: "owner", hidden: true }],
    ["Only you", "flow.excalidraw", "drawings", { rule: "owner", hidden: true }],
    ["Agents on vm2", "plan.pdf", "uploads", { rule: "machine", machine_id: "m_2", hidden: false }],
    ["All my agents", "plan.pdf", "uploads", { rule: "agents", hidden: false }],
  ])("%s for %s is just that", async (label, name, call, audience) => {
    notesStartPref.set(start);
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
      "GET /api/v1/machines": () => ({ body: { machines: [{ id: "m_2", name: "vm2", created_at: 0, last_seen_at: 0, sessions: 0 }] } }),
      [`POST /api/v1/artifacts/${call}`]: () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
    });
    services.upload = async () => [];
    renderWith(<UploadDialog files={[new File(["{}"], name)]} onClose={() => {}} />, services);
    if (call === "drawings") await screen.findByLabelText("Add as a drawing you can edit");
    fireEvent.click(await screen.findByRole("radio", { name: label }));
    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    await waitFor(() => expect(f.of("POST", `/api/v1/artifacts/${call}`)).toHaveLength(1));
    expect(f.of("POST", `/api/v1/artifacts/${call}`)[0]!.body).toMatchObject(audience);
  });
});

describe("when the server says that the file isn't there", () => {
  const missing = { kind: "invalid", message: 'file "plan.pdf" (ca978112ca1b) is not uploaded', reason: "not_uploaded" };
  function setUp(refusals: number) {
    const { services, f } = makeServices({
      "POST /api/v1/artifacts/uploads": () =>
        refusals-- > 0 ? { status: 400, body: { error: missing } } : { body: { artifact_id: "t_9", post_id: "p", version: 1 } },
    });
    const upload = vi.fn(async (files: File[]) => files.map(({ name, size, type }) => ({ sha256: "s", name, size, type })));
    services.upload = upload;
    const onClose = vi.fn();
    renderWith(<UploadDialog files={[new File(["a"], "plan.pdf", { type: "application/pdf" })]} onClose={onClose} />, services);
    return { upload, onClose, done: () => fireEvent.click(screen.getByRole("button", { name: "Done" })), f };
  }

  it("Done brings it up again by itself", async () => {
    const { upload, onClose, done } = setUp(1);
    done();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(upload).toHaveBeenCalledTimes(2);
  });

  it("the row doesn't say uploaded, and the next Done uploads anew", async () => {
    const { upload, onClose, done, f } = setUp(2);
    done();
    expect((await screen.findByRole("alert")).textContent).toContain("The upload didn't reach the server's storage. Try again.");
    expect(screen.queryByText(/· uploaded/)).toBeNull();
    done();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(upload).toHaveBeenCalledTimes(3);
    const ids = f.of("POST", "/api/v1/artifacts/uploads").map((c) => (c.body as { retry_id: string }).retry_id);
    expect(new Set(ids).size).toBe(1);
  });
});

const batch = (n: number) => Array.from({ length: n }, (_, i) => new File(["x"], `p${i + 1}.png`, { type: "image/png" }));

it.each([19, 20, 21, 45])("only sends the first twenty of %i pictures", async (n) => {
  const { services } = makeServices({
    "POST /api/v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
  });
  const upload = vi.fn(async (files: File[]) => files.map(({ name, size, type }) => ({ sha256: "s", name, size, type })));
  services.upload = upload;
  const files = batch(n);
  const close = vi.fn();
  renderWith(<UploadDialog files={files} onClose={close} />, services);
  const notice = screen.queryByText(/you can attach up to/);
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(upload.mock.calls.map(([sent]) => sent.map((f) => f.name))).toEqual([files.slice(0, 20).map((f) => f.name)]);
  if (n <= 20) expect(notice).toBeNull();
  else
    expect(notice?.textContent).toBe(
      n === 21
        ? "p21.png wasn't added: you can attach up to 20 files."
        : "p21.png, p22.png, p23.png, p24.png, p25.png and 20 more weren't added: you can attach up to 20 files.",
    );
});

it("cancels a large pick without sending it or counting it against the next one", async () => {
  const { services } = makeServices({});
  services.upload = vi.fn();
  renderWith(<UploadHost />, services);
  act(() => requestUpload(batch(21)));
  const dialog = await screen.findByRole("dialog");
  expect(dialog.textContent).toContain("p21.png wasn't added");
  act(() => requestUpload(batch(20)));
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
  expect((await screen.findByRole("dialog", { name: "Upload 20 files" })).textContent).not.toContain("p21.png");
  expect(services.upload).not.toHaveBeenCalled();
});
