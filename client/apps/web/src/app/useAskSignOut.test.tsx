// What a sign-out counts in this browser: what this page holds, what its storage holds, also from other tabs and from before
// an update, and what was written while the question was open.
import { act, fireEvent, screen } from "@testing-library/react";
import { DraftHold, type Source } from "@cadenza/app-state";
import { beforeEach, expect, it, vi } from "vitest";
import { useAnswers, type Answers } from "../features/artifact/cards/answers.ts";
import { draftOwner, keepUnsaved } from "../features/artifact/editor/unsavedDrafts.ts";
import { AboutSection } from "../features/settings/AboutSection.tsx";
import { keepUnsentNote } from "./keptNotes.ts";
import { makeServices, renderWith } from "./test/helpers.tsx";
import { words } from "./unsentStore.ts";
import { forgetWords, HOME } from "./unsentWords.ts";
import { lostHere } from "./useAskSignOut.tsx";

const WORK: Source = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };

let room = true;
const noRoom = () => (room = false);
const storage = Object.getPrototypeOf(localStorage) as Storage;
const setItem = storage.setItem;
vi.spyOn(storage, "setItem").mockImplementation(function (this: Storage, key: string, value: string) {
  if (!room) throw new Error("full");
  setItem.call(this, key, value);
});

beforeEach(() => void (room = true));

/** The answers of a form on this page. */
function form(source?: Source): Answers {
  let answers!: Answers;
  function Form() {
    answers = useAnswers();
    return null;
  }
  renderWith(<Form />, { ...makeServices({}).services, ...(source ? { source } : {}) }).unmount();
  return answers;
}

/** Another tab writes an answer. */
function elsewhere(key: string, note: string) {
  const at = `cadenza.unsent/home/answer/${key}`;
  const [oldValue, newValue] = [localStorage.getItem(at), JSON.stringify({ note })];
  localStorage.setItem(at, newValue);
  act(() => void window.dispatchEvent(new StorageEvent("storage", { key: at, oldValue, newValue })));
}

it("counts words the browser had no room for, and none that were forgotten", () => {
  noRoom();
  const answers = form();
  expect(lostHere("Signing out")).toBe("");
  act(() => answers.keep("q_1", { note: "Monday" }));
  expect(localStorage.length).toBe(0);
  expect(lostHere("Signing out")).toBe("Not sent yet: 1 answer. Signing out deletes it from this browser.");
  forgetWords();
  expect(lostHere("Signing out")).toBe("");
});

it("counts an answer it had no room for in an added source too, when signing out of this server", () => {
  noRoom();
  const answers = form(WORK);
  act(() => answers.keep("q_1", { note: "Monday" }));
  expect(localStorage.length).toBe(0);
  expect(lostHere("Signing out", WORK.id)).toContain("1 answer.");
  expect(lostHere("Signing out")).toContain("1 answer.");
});

it("counts canvas text it had no room for in an added source too, when signing out of this server", () => {
  noRoom();
  const content = { title: "", body: "Half a plan", files: [] };
  keepUnsaved(draftOwner(WORK.id), "new", { content, error: null, hold: new DraftHold(makeServices({}).services.client) });
  expect(lostHere("Signing out", WORK.id)).toContain("text in 1 canvas.");
  expect(lostHere("Signing out")).toContain("text in 1 canvas.");
});

it("counts the text of a canvas that saves itself and that the server never got", () => {
  keepUnsentNote("e1", { scope: WORK.id, note: "d:n1", kept: { text: "typed" }, at: 1 });
  expect(lostHere("Signing out", WORK.id)).toBe("Not sent yet: text in 1 canvas. Signing out deletes it from this browser.");
  expect(lostHere("Signing out")).toContain("text in 1 canvas.");
});

it("counts drawings that were not saved: new, changed and in a note", () => {
  for (const key of ["new", "t1", "n1/map.excalidraw"]) words.keep(HOME, "drawing", key, "{}");
  words.keep(WORK.id, "drawing", "t2", "{}");
  expect(lostHere("Signing out", WORK.id)).toBe("Not sent yet: 1 drawing. Signing out deletes it from this browser.");
  expect(lostHere("Signing out")).toBe("Not sent yet: 4 drawings. Signing out deletes them from this browser.");
});

it("counts what another tab wrote where this one holds only a space", () => {
  const answers = form();
  act(() => answers.keep("q_1", { note: " " }));
  expect(lostHere("Signing out")).toBe("");
  elsewhere("q_1", "Monday");
  expect(lostHere("Signing out")).toContain("Not sent yet: 1 answer.");
});

it("counts an answer a tab holds from before the update, for this server only", () => {
  sessionStorage.setItem("cadenza.answer.q_old", JSON.stringify({ note: "Monday" }));
  expect(form().read("q_old").note).toBe("Monday");
  expect(lostHere("Signing out")).toContain("Not sent yet: 1 answer.");
  expect(lostHere("Signing out", WORK.id)).toBe("");
});

it("asks again when another tab wrote something while the question was open", async () => {
  const logout = vi.fn();
  renderWith(<AboutSection version={null} onLogout={logout} />, makeServices({}).services);
  elsewhere("q_1", "Monday");
  fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
  elsewhere("q_2", "Tuesday");
  const leave = () => act(async () => void fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" })));
  await leave();
  expect(logout).not.toHaveBeenCalled();
  expect(screen.getByRole("dialog").textContent).toContain("Not sent yet: 2 answers.");
  expect(screen.getByRole("alert").textContent).toContain("changed while this was open");
  await leave();
  expect(logout).toHaveBeenCalledOnce();
  expect(screen.queryByRole("dialog")).toBeNull();
});
