import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { DraftHold } from "@cadenza/app-state";
import { createClient, PlainError } from "@cadenza/app-transport";
import { unsent } from "../../lib/unsent";
import { screenReaderProblems } from "../../test/a11y";
import { noteMocks } from "../../test/noteMocks";
import { screenReaderOn } from "../../test/reader";
import { aSource, shellOf } from "../../test/shellSources";
import { serverOf } from "../../test/source";
import { tap, withClock } from "../../test/tap";
import { forgetUnsavedCanvases, unsavedCanvases } from "../canvas/unsavedCanvases";
import { SourceScreen } from "./SourceScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);

const HOME = aSource("http://cz.local:8080", "Home");
const WORK = aSource("https://work.example", "Work");
const GOING = { ...HOME, removedElsewhere: true as const };

async function show(source = HOME, signedIn = true) {
  const { client } = serverOf({ version: { mode: "local", server: "0.3.16" }, access: { level: 2 } });
  const s = shellOf([source, WORK], { signedIn: signedIn ? [source.id] : [], client });
  const view = await render(<SourceScreen sourceId={source.id} />, { wrapper: s.Wrapper });
  return { ...s, view };
}
const press = (id: string) => fireEvent.press(screen.getByTestId(id));

afterEach(async () => {
  await Promise.all([unsent.forget(HOME.id), forgetUnsavedCanvases(HOME.id)]);
  noteMocks.reset();
});

describe("a server's page", () => {
  it("has its name, its address, its settings and the ways to leave", async () => {
    const reader = screenReaderOn();
    const { shell } = await show();
    expect(await reader.focused()).toEqual(["Home"]);
    reader.off();
    expect(screen.getByLabelText("Address, cz.local:8080")).toBeTruthy();
    const rows = screen.getAllByRole("button").map((b) => b.props.accessibilityLabel as string);
    expect(rows).toEqual(["Back", "Agent access, Same computer", "Devices", "Sharing", "Server", "Sign out", "Remove from this phone"]);
    await press("row-access");
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-setting", source: HOME.id, page: "access" } });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has only the ways in and out while signed out", async () => {
    const { shell } = await show(HOME, false);
    const rows = screen.getAllByRole("button").map((b) => b.props.accessibilityLabel as string);
    expect(rows).toEqual(["Back", "Sign in", "Remove from this phone"]);
    await press("source-sign-in");
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: HOME.url, trusted: true } });
  });

  it("says where its server moved, and signs in there only when pressed", async () => {
    const { client } = serverOf({ version: { mode: "local", server: "0.3.16" }, access: { level: 2 } });
    const s = shellOf([HOME, WORK], { signedIn: [HOME.id], client });
    Object.assign(s.sources, { movedTo: { [HOME.id]: "https://notes.example.com" } });
    await render(<SourceScreen sourceId={HOME.id} />, { wrapper: s.Wrapper });
    expect(screen.getByText("Home moved to notes.example.com.")).toBeTruthy();
    expect(s.shell.nav).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Use this address" }));
    expect(s.shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: HOME.url, trusted: true } });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("renames it when the field is left, only when the name changed, and never to nothing", async () => {
    const { sources } = await show();
    const field = () => screen.getByTestId("server-name");
    await fireEvent(field(), "endEditing");
    await fireEvent.changeText(field(), "  ");
    expect(screen.getByRole("header", { name: "Home" })).toBeTruthy();
    await fireEvent(field(), "endEditing");
    expect(field().props.value).toBe("Home");
    expect(sources.rename).not.toHaveBeenCalled();
    await fireEvent.changeText(field(), "Homelab");
    expect(screen.getByRole("header", { name: "Homelab" })).toBeTruthy();
    await fireEvent(field(), "endEditing");
    expect(sources.rename).toHaveBeenCalledWith(HOME.id, "Homelab");
  });

  it("keeps a name typed just before the page is left", async () => {
    const { sources, view } = await show();
    await fireEvent.changeText(screen.getByTestId("server-name"), "Homelab");
    await view.unmount();
    expect(sources.rename).toHaveBeenCalledWith(HOME.id, "Homelab");
  });
});

describe("leaving a server", () => {
  it("asks before signing out, in one question, and lets the person stay", async () => {
    const { shell, sources } = await show();
    await press("source-sign-out");
    expect(screen.getByRole("header", { name: "Sign out of Home?" })).toBeTruthy();
    expect(screen.queryByText(/Not sent yet/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Stay" }));
    expect(sources.signOut).not.toHaveBeenCalled();
    await press("source-sign-out");
    await press("ask-yes");
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Signed out"));
    expect(sources.signOut).toHaveBeenCalledWith(HOME.id);
  });

  it("doesn't start signing in again on a double tap on Sign out", () =>
    withClock(async (later) => {
      const { shell, view } = await show();
      later(1000);
      shell.sources.conns[HOME.id]!.signedIn = false;
      later(200);
      await view.rerender(<SourceScreen sourceId={HOME.id} />);
      await tap(screen.getByTestId("source-sign-in"));
      expect(shell.nav).not.toHaveBeenCalled();
      later(500);
      await tap(screen.getByTestId("source-sign-in"));
      expect(shell.nav).toHaveBeenCalled();
    }));

  it("says what was not sent before signing out or removing deletes it", async () => {
    const { sources } = await show();
    unsent.keep("other", "q_1", { note: "Another source's" });
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    unsent.keep(HOME.id, "q_2", { choice: "Red", queued: "1" });
    unsent.keep(HOME.id, "p_1.comment", { text: "Shorter" });
    const text = { content: { title: "", body: "Half a plan", files: [] }, error: null, hold: new DraftHold(createClient()) };
    unsavedCanvases.keep(unsavedCanvases.owner(HOME.id), "new", text);
    await press("source-sign-out");
    expect(
      screen.getByText(/^Not sent yet: 2 answers, 1 comment and text in 1 note\. Signing out deletes them from this phone\./),
    ).toBeTruthy();
    await press("ask-no");
    await press("source-remove");
    expect(screen.getByText(/2 answers, 1 comment and text in 1 note\. Removing it deletes them from this phone\./)).toBeTruthy();
    await press("ask-no");
    await press("source-sign-out");
    await fireEvent.press(screen.getByRole("button", { name: "Delete and sign out" }));
    await waitFor(() => expect(sources.signOut).toHaveBeenCalledWith(HOME.id));
    await unsent.forget("other");
  });

  it("asks before removing it, and says why when it can't", async () => {
    const { shell, sources } = await show();
    await press("source-remove");
    expect(screen.getByRole("header", { name: "Remove Home from this phone?" })).toBeTruthy();
    expect(screen.getByText("Nothing on Home changes")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(sources.remove).not.toHaveBeenCalled();
    sources.remove.mockRejectedValueOnce(new PlainError("Storage is locked"));
    await press("source-remove");
    await press("ask-yes");
    expect(await screen.findByText("Storage is locked.")).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
    await press("ask-yes");
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Removed from this phone"));
    expect(sources.remove).toHaveBeenLastCalledWith(HOME.id);
  });

  it("says that a server another device removed goes with signing out", async () => {
    await show(GOING);
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    await press("source-sign-out");
    expect(screen.queryByText(/stays in your sources/)).toBeNull();
    expect(screen.getByText(/Home will also be removed from this phone, because you removed it on another device\.$/)).toBeTruthy();
  });

  it("marks a server another device removed, and asks before what waits for it is deleted", async () => {
    const { sources } = await show(GOING);
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    expect(screen.getAllByText("Removed on another device. It stays on this phone until what you wrote here is sent.")).toHaveLength(1);
    await press("source-remove");
    expect(screen.getByText(/Not sent yet: 1 answer\. Removing it deletes it from this phone\./)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Stay" }));
    expect(sources.remove).not.toHaveBeenCalled();
    await press("source-remove");
    await fireEvent.press(screen.getByRole("button", { name: "Delete and remove" }));
    await waitFor(() => expect(sources.remove).toHaveBeenCalledWith(HOME.id));
  });

  it("asks only once it knows how many notes wait", async () => {
    const { sources } = await show(GOING);
    const store = noteMocks.notes.of(HOME.id);
    await store.put({ key: "n1", text: { title: "Idea", body: "typed on a train", files: [] }, updatedAt: 1, unsent: true });
    const all = await store.list();
    let give = () => {};
    jest.spyOn(store, "list").mockReturnValue(new Promise((r) => (give = () => r(all))));
    await press("source-remove");
    expect(screen.queryByTestId("ask-sheet")).toBeNull();
    await act(async () => give());
    expect(screen.getByRole("button", { name: "Delete and remove" })).toBeTruthy();
    expect(screen.getByText(/Not sent yet: text in 1 note\. Removing it deletes it from this phone\./)).toBeTruthy();
    expect(sources.remove).not.toHaveBeenCalled();
  });

  it.each([
    ["source-sign-out", "signOut"],
    ["source-remove", "remove"],
  ] as const)("deletes nothing on the first press when more waits than the question said: %s", async (button, action) => {
    const { sources } = await show();
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    await press(button);
    await act(async () => unsent.keep(HOME.id, "q_2", { note: "Tuesday" }));
    await press("ask-yes");
    expect(sources[action]).not.toHaveBeenCalled();
    expect(screen.getByText(/Not sent yet: 2 answers\./)).toBeTruthy();
    expect(screen.getByText("The unsent items changed while this was open. Check them again before you continue.")).toBeTruthy();
    await press("ask-yes");
    await waitFor(() => expect(sources[action]).toHaveBeenCalledWith(HOME.id));
  });

  it("says when the phone could not read everything written for it", async () => {
    const { sources } = await show();
    jest.spyOn(noteMocks.notes.of(HOME.id), "readable").mockResolvedValue(false);
    await press("source-sign-out");
    expect(sources.signOut).not.toHaveBeenCalled();
    expect(screen.getByText(/^This phone couldn't read everything you wrote, so some of it may not have been sent\./)).toBeTruthy();
  });

  it("counts a note the server has not got, and none it has", async () => {
    await show();
    const text = { title: "Idea", body: "typed on a train", files: [] };
    await noteMocks.notes.of(HOME.id).put({ key: "n1", text, updatedAt: 1, unsent: true });
    await noteMocks.notes.of(HOME.id).put({ key: "n2", text, updatedAt: 1 });
    await waitFor(async () => {
      await press("source-sign-out");
      expect(screen.getByText(/^Not sent yet: text in 1 note\. Signing out deletes it from this phone\./)).toBeTruthy();
    });
  });
});

it("names the server in the question before leaving one of two namesakes", async () => {
  await show({ ...HOME, name: WORK.name });
  await press("source-sign-out");
  expect(screen.getByRole("header", { name: /Sign out of Work.*cz.local:8080/ })).toBeTruthy();
});
