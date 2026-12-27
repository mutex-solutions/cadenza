// Who can read a note before it had a version: only its writer, until they allow more or chose otherwise.
import { noteServer } from "@cadenza/app-state/test/notes";
import { ToastView } from "@cadenza/ui-web";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { notesStartPref } from "../../../app/notePrefs.ts";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const answers: Record<string, unknown> = {
  "/api/v1/access": { level: 4, new_readers: 0 },
  "/api/v1/artifacts/t_1/access": { artifact_id: "t_1", rule: "owner", hidden: true, grants: [], editors: [], readers: 0 },
  "/api/v1/artifacts/t_1/copies": { copies: [] },
  "/api/v1/access-requests": { requests: [] },
  "/api/v1/machines": { machines: [] },
  "/api/v1/sessions": { sessions: [] },
};
let server: ReturnType<typeof noteServer>;

async function open() {
  server = noteServer(({ path }) => (answers[path] ? { body: answers[path] } : undefined));
  const { services } = makeServices({}, { fetch: server.fetch });
  const before = made.length;
  renderWith(
    <>
      <NotePage />
      <ToastView toaster={services.toaster} />
    </>,
    services,
  );
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { editor };
}
const type = (editor: FakeEditor, text: string) => act(() => editor.type(text));
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  history.replaceState(null, "", "/new");
});
afterEach(() => {
  vi.useRealTimers();
  notesStartPref.set("owner");
  answers["/api/v1/access"] = { level: 4, new_readers: 0 };
});

describe("a new note", () => {
  it("follows the access level once the person chose that agents see the title, and says so to the server", async () => {
    notesStartPref.set("level");
    const { editor } = await open();
    await type(editor, "Plan");
    await pause();
    expect(server.saves()[0]?.only_you).toBe(false);
  });

  it("says from the first moment that agents will see the title", async () => {
    notesStartPref.set("level");
    answers["/api/v1/access"] = { level: 2, new_readers: 0 };
    await open();
    expect(screen.getByRole("button", { name: "Agents will see the title" })).toBeTruthy();
    expect(screen.queryByText("Only you")).toBeNull();
  });

  it("says at the level Everything that agents will read it, and goes on saying how this note started", async () => {
    notesStartPref.set("level");
    await open();
    expect(await screen.findByRole("button", { name: "All my agents" })).toBeTruthy();
    // Chosen elsewhere, for the notes after this one.
    act(() => notesStartPref.set("owner"));
    expect(screen.getByRole("button", { name: "All my agents" })).toBeTruthy();
  });

  it("lets the person allow agents in one press, before the note had a version", async () => {
    const { editor } = await open();
    fireEvent.click(screen.getByRole("button", { name: "Only you" }));
    expect(await screen.findByText("Write something first, then choose who can read it.")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    await type(editor, "Plan");
    fireEvent.click(screen.getByRole("button", { name: "Only you" }));
    expect(await screen.findByRole("dialog")).toBeTruthy();
    expect(server.text("t_1")).toBeDefined();
    // The page is still the note, and goes on saving.
    await type(editor, "Plan\nmore");
    await pause();
    expect(server.saves().at(-1)?.body).toBe("more");
  });

  it("does not say it of a note that is Only you, whatever the level", async () => {
    await open();
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.queryByText(/Your agents can read notes/)).toBeNull();
  });

  it("says once, at level Everything, that agents read along, and Make new notes Only you does it for this one too", async () => {
    notesStartPref.set("level");
    const { editor } = await open();
    expect(await screen.findByText(/Your agents can read notes while you write them\./)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Make new notes Only you" }));
    expect(screen.queryByText(/Your agents can read notes/)).toBeNull();
    expect(notesStartPref.get()).toBe("owner");
    await type(editor, "Plan\nwords");
    await pause();
    expect(server.saves()[0]?.only_you).toBe(true);
  });
});
