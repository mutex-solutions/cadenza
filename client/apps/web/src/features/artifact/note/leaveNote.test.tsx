// A note is never left with words that neither the server nor this browser has.
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { navigate, usePath } from "../../../app/router.tsx";
import { fullStorage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

let server = noteServer();
function App() {
  return usePath() === "/a/t_1/edit" ? <NotePage id="t_1" /> : <p>Another screen</p>;
}
async function open() {
  const { services } = makeServices({}, { fetch: server.fetch });
  const before = made.length;
  renderWith(<App />, services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return editor;
}
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));
const question = () => screen.findByRole("dialog", { name: "Your changes aren't saved" });
const away = () => screen.queryByText("Another screen");

beforeEach(() => {
  server = noteServer();
  server.note("t_1", "Trip\nMeet at 8.");
  history.replaceState(null, "", "/a/t_1/edit");
});
afterEach(() => vi.unstubAllGlobals());

const ways: [string, () => void][] = [
  ["the app's Back", () => press(/Back/)],
  ["a link of the sidebar", () => navigate("/a/t_2")],
];
it.each(ways)("with a full browser and no server, %s keeps the note open until the person chooses", async (_, go) => {
  const editor = await open();
  const copied = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
  const room = fullStorage();
  server.state.down = true;
  act(() => editor.type("Trip\nMeet at 9."));
  act(go);
  await question();
  expect(away()).toBeNull();
  press("Copy text");
  await screen.findByText("Copied");
  expect(copied.mock.calls.at(-1)?.[0]).toContain("Meet at 9.");
  press("Try again");
  await screen.findByText("Still not saved.");
  press("Close");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(editor.text()).toContain("Meet at 9.");

  act(go);
  await question();
  press("Leave without them");
  await waitFor(() => expect(away()).toBeTruthy());
  room();
});

it("goes on by itself once Try again saved it", async () => {
  const editor = await open();
  fullStorage();
  server.state.down = true;
  act(() => editor.type("Trip\nMeet at 9."));
  press(/Back/);
  await question();
  server.state.down = false;
  press("Try again");
  await waitFor(() => expect(away()).toBeTruthy());
});

it("asks nothing when the server has the words in time, or this browser does", async () => {
  const editor = await open();
  const room = fullStorage();
  act(() => editor.type("Trip\nMeet at 9."));
  press(/Back/);
  await waitFor(() => expect(away()).toBeTruthy());
  expect(screen.queryByRole("dialog")).toBeNull();

  room();
  act(() => navigate("/a/t_1/edit"));
  await waitFor(() => expect(made.at(-1)).not.toBe(editor));
  const again = made.at(-1) as FakeEditor;
  await waitFor(() => expect(again.box.closest("[hidden]")).toBeNull());
  server.state.down = true;
  act(() => again.type("Trip\nMeet at 10."));
  press(/Back/);
  expect(away()).toBeTruthy();
});
