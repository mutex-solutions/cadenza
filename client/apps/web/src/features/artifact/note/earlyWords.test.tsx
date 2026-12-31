// What was typed before the editor stood, when the editor comes late, not at all, or takes no words.
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { navigate, usePath } from "../../../app/router.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { made, type FakeEditor } from "./test/fakeEditor.ts";
import { noTyping } from "./typedAhead.ts";

const file = vi.hoisted(() => ({ came: Promise.resolve() }));
vi.mock("./loadEditor.ts", () => ({ loadEditor: () => file.came.then(() => import("./test/fakeEditor.ts")) }));

const long = { id: "", handle: "long", name: "Long", server: "" };
let role = "";
let server = noteServer();
function App() {
  return usePath() === "/a/t_1/edit" ? <NotePage id="t_1" /> : <p>Another screen</p>;
}
const field = () => document.querySelector<HTMLTextAreaElement>("body > textarea");
const question = () => screen.queryByRole("dialog", { name: "Your changes aren't saved" });
const away = () => screen.queryByText("Another screen");
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));
const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const text = () => (made.at(-1) as FakeEditor).box.value;

/** Holds the editor's file back until the function it returns is called. */
function hold(): () => Promise<void> {
  let go = () => {};
  file.came = new Promise((done) => (go = done));
  return () => act(async () => go());
}
function openAndType(words: string) {
  const { services } = makeServices({}, { fetch: server.fetch });
  const view = renderWith(<App />, services);
  field()!.value = words;
  return view;
}
async function copyFromQuestion(): Promise<string | undefined> {
  const copied = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
  press("Copy text");
  await screen.findByText("Copied");
  return copied.mock.calls.at(-1)?.[0];
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  file.came = Promise.resolve();
  role = "";
  server = noteServer(({ path }) => {
    if (!role) return undefined;
    if (path === "/api/v1/version") return { body: { features: ["notes", "share"] } };
    if (path === "/api/v1/artifacts/t_1/sharing") return { body: { role, owner: long, people: [], links: [], copies: [] } };
    return undefined;
  });
  server.note("t_1", "one");
  history.replaceState(null, "", "/a/t_1/edit");
});
afterEach(() => {
  noTyping();
  vi.useRealTimers();
});

it("waits for a late editor on the way out, saves what was typed, and asks nothing", async () => {
  const come = hold();
  openAndType(" kept");
  act(() => navigate("/a/t_2"));
  await wait(1_500);
  expect(question()).toBeNull();
  expect(away()).toBeNull();
  await come();
  await waitFor(() => expect(away()).toBeTruthy());
  expect(question()).toBeNull();
  expect(server.saves().at(-1)).toMatchObject({ body: "one kept" });
});

it("asks when the editor doesn't come in two seconds, and gives the words to copy", async () => {
  hold();
  openAndType("my words");
  act(() => navigate("/a/t_2"));
  await wait(1_900);
  expect(question()).toBeNull();
  await wait(200);
  expect(question()).toBeTruthy();
  expect(await copyFromQuestion()).toBe("my words");
  expect(away()).toBeNull();
});

it("writes nothing into a note that waits for a choice, keeps the words for the way out, and puts them in after it", async () => {
  server.oldDraft("d_old", "t_1", "one and private");
  openAndType(" typed");
  fireEvent.click(await screen.findByRole("button", { name: "Show" }));
  await wait(100);
  expect(text()).toBe("T\none");
  expect(field()?.value).toBe(" typed");
  press(/Back/);
  await waitFor(() => expect(question()).toBeTruthy());
  expect(await copyFromQuestion()).toBe(" typed");
  press("Close");
  press("Discard");
  await waitFor(() => expect(text()).toBe("T\none typed"));
  expect(field()).toBeNull();
});

it("gives a note that waits for a choice the keyboard when nothing was typed", async () => {
  server.oldDraft("d_old", "t_1", "one and private");
  openAndType("");
  fireEvent.click(await screen.findByRole("button", { name: "Show" }));
  await waitFor(() => expect(field()).toBeNull());
  expect(document.activeElement).toBe((made.at(-1) as FakeEditor).box);
});

it("keeps the words where somebody may only read the note", async () => {
  role = "view";
  openAndType("my words");
  await waitFor(() => expect(question()).toBeTruthy());
  await wait(1_000);
  expect(question()).toBeTruthy();
  expect(await copyFromQuestion()).toBe("my words");
  press("Leave without them");
  await waitFor(() => expect(away()).toBeTruthy());
  expect(field()).toBeNull();
});

it("gives the page's keys back at once where there is no note", async () => {
  server.notes.clear();
  openAndType("");
  await screen.findByText(/Couldn't open this note\./);
  expect(field()).toBeNull();
});

it("ends the field with the page", () => {
  hold();
  const view = openAndType("words");
  view.unmount();
  expect(field()).toBeNull();
});

it("keeps what somebody types as the note can't be opened, for the next try", async () => {
  server.state.down = true;
  const { services } = makeServices({}, { fetch: server.fetch });
  renderWith(<App />, services);
  expect(await screen.findByText(/Couldn't open this note\./)).toBeTruthy();
  expect(document.activeElement).toBe(field());
  field()!.value = " more";
  await wait(2_000);
  server.state.down = false;
  press("Try again");
  await waitFor(() => expect(text()).toBe("T\none more"));
});
