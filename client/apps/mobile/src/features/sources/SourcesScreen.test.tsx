import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { DraftHold, HOSTED_URL } from "@cadenza/app-state";
import { createClient, PlainError } from "@cadenza/app-transport";
import { unsent } from "../../lib/unsent";
import { noteMocks } from "../../test/noteMocks";
import { aSource, shellOf } from "../../test/shellSources";
import { tap, withClock } from "../../test/tap";
import { forgetUnsavedCanvases, unsavedCanvases } from "../canvas/unsavedCanvases";
import { SourcesScreen } from "./SourcesScreen";
import { screenReaderProblems } from "../../test/a11y";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);

const HOME = aSource("http://cz.local:8080", "Home");
const HOSTED = aSource(HOSTED_URL, "Cadenza");

describe("SourcesScreen", () => {
  it("shows each source signed in or out, and signs in to a signed-out one", async () => {
    const onAdd = jest.fn();
    const { Wrapper } = shellOf([HOME, HOSTED], { signedIn: [HOSTED.id] });
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: Wrapper });
    expect(screen.getByText("cz.local:8080 · Signed out")).toBeTruthy();
    expect(screen.getByText("cadenza.mutex.solutions · Signed in")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to Home" }));
    expect(onAdd).toHaveBeenCalledWith(HOME.url);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("names the source on every button, so two sources don't sound the same", async () => {
    const { Wrapper } = shellOf([HOME, HOSTED], { signedIn: [HOSTED.id] });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    for (const name of ["Sign in to Home", "Remove Home", "Sign out of Cadenza", "Remove Cadenza"]) {
      expect(screen.getByRole("button", { name })).toBeTruthy();
    }
  });

  it("adds a source, and offers the hosted one only when it isn't there", async () => {
    const onAdd = jest.fn();
    const { Wrapper } = shellOf([HOME]);
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Add a source" }));
    expect(onAdd).toHaveBeenLastCalledWith();
    await fireEvent.press(screen.getByRole("button", { name: "cadenza.mutex.solutions" }));
    expect(onAdd).toHaveBeenLastCalledWith(HOSTED_URL);

    const two = shellOf([HOME, HOSTED]);
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: two.Wrapper });
    expect(screen.queryByRole("button", { name: "cadenza.mutex.solutions" })).toBeNull();
  });

  it("doesn't offer the hosted one when a source's server has Cadenza Hosted turned off, and says why", async () => {
    const { Wrapper } = shellOf([HOME], { hostedOffBy: HOME });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    expect(screen.getByRole("button", { name: "Add a source" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "cadenza.mutex.solutions" })).toBeNull();
    expect(screen.getByText("Home has Cadenza Hosted turned off, so it isn't offered here.")).toBeTruthy();
  });

  it("signs out at once when nothing waits", async () => {
    const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    unsent.keep("other", "q_1", { note: "Another source's" });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByTestId("source-sign-out"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Signed out"));
    expect(sources.signOut).toHaveBeenCalledWith(HOME.id);
    expect(screen.queryByTestId("confirm-sheet")).toBeNull();
    await unsent.forget("other");
  });

  it("doesn't start signing in again on a double tap on Sign out", () =>
    withClock(async (later) => {
      const onAdd = jest.fn();
      const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
      const { rerender } = await render(<SourcesScreen onAdd={onAdd} />, { wrapper: Wrapper });
      later(1000);
      await tap(screen.getByTestId("source-sign-out"));
      await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Signed out"));
      shell.sources.conns[HOME.id]!.signedIn = false;
      later(200);
      await rerender(<SourcesScreen onAdd={onAdd} />);
      await tap(screen.getByRole("button", { name: "Sign in to Home" }));
      expect(onAdd).not.toHaveBeenCalled();
      later(500);
      await tap(screen.getByRole("button", { name: "Sign in to Home" }));
      expect(onAdd).toHaveBeenCalledWith(HOME.url);
    }));

  it("says what was not sent before signing out or removing deletes it, and lets the person stay", async () => {
    const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    unsent.keep(HOME.id, "q_2", { choice: "Red", queued: "1" });
    unsent.keep(HOME.id, "p_1.comment", { text: "Shorter" });
    const text = { content: { title: "", body: "Half a plan", files: [] }, error: null, hold: new DraftHold(createClient()) };
    unsavedCanvases.keep(unsavedCanvases.owner(HOME.id), "new", text);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByTestId("source-sign-out"));
    expect(screen.getByRole("header", { name: "Sign out of Home?" })).toBeTruthy();
    expect(
      screen.getByText(/^Not sent yet: 2 answers, 1 comment and text in 1 note\. Signing out deletes them from this phone\./),
    ).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Stay signed in" }));
    expect(sources.signOut).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    expect(screen.getByText(/2 answers, 1 comment and text in 1 note\. Removing it deletes them from this phone\.$/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    await fireEvent.press(screen.getByTestId("source-sign-out"));
    await fireEvent.press(screen.getByRole("button", { name: "Delete and sign out" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Signed out"));
    expect(sources.signOut).toHaveBeenCalledWith(HOME.id);
    await Promise.all([unsent.forget(HOME.id), forgetUnsavedCanvases(HOME.id)]);
  });

  it("does not promise that a source another device removed stays after signing out", async () => {
    const { Wrapper } = shellOf([{ ...HOME, removedElsewhere: true }, HOSTED], { signedIn: [HOME.id] });
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Sign out of Home" }));
    const promise = screen.queryByText(/stays in your sources/);
    expect(screen.getByText(/Home will also be removed from this phone, because you removed it on another device\.$/)).toBeTruthy();
    await unsent.forget(HOME.id);
    expect(promise).toBeNull();
  });

  it("marks a source another device removed, and asks before what waits for it is deleted", async () => {
    const { sources, Wrapper } = shellOf([{ ...HOME, removedElsewhere: true }, HOSTED], { signedIn: [HOME.id] });
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    expect(screen.getAllByText("Removed on another device. It stays on this phone until what you wrote here is sent.")).toHaveLength(1);
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    expect(screen.getByText(/Not sent yet: 1 answer\. Removing it deletes it from this phone\.$/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Stay" }));
    expect(sources.remove).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    await fireEvent.press(screen.getByRole("button", { name: "Delete and remove" }));
    await waitFor(() => expect(sources.remove).toHaveBeenCalledWith(HOME.id));
    await unsent.forget(HOME.id);
  });

  it("asks only once it knows how many notes wait", async () => {
    const { sources, Wrapper } = shellOf([{ ...HOME, removedElsewhere: true }], { signedIn: [HOME.id] });
    const store = noteMocks.notes.of(HOME.id);
    await store.put({ key: "n1", text: { title: "Idea", body: "typed on a train", files: [] }, updatedAt: 1, unsent: true });
    const all = await store.list();
    let give = () => {};
    jest.spyOn(store, "list").mockReturnValue(new Promise((r) => (give = () => r(all))));
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    expect(screen.queryByTestId("confirm-sheet")).toBeNull();
    await act(async () => give());
    expect(screen.getByRole("button", { name: "Delete and remove" })).toBeTruthy();
    expect(screen.getByText(/Not sent yet: text in 1 note\. Removing it deletes it from this phone\.$/)).toBeTruthy();
    expect(sources.remove).not.toHaveBeenCalled();
    noteMocks.reset();
  });

  it.each([
    ["source-sign-out", "signOut"],
    ["Remove Home", "remove"],
  ] as const)("deletes nothing on the first press when more waits than the question said: %s", async (button, action) => {
    const { sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    unsent.keep(HOME.id, "q_1", { note: "Monday" });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(action === "remove" ? screen.getByRole("button", { name: button }) : screen.getByTestId(button));
    await act(async () => unsent.keep(HOME.id, "q_2", { note: "Tuesday" }));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(sources[action]).not.toHaveBeenCalled();
    expect(screen.getByText(/Not sent yet: 2 answers\./)).toBeTruthy();
    expect(screen.getByText("The unsent items changed while this was open. Check them again before you continue.")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() => expect(sources[action]).toHaveBeenCalledWith(HOME.id));
    await unsent.forget(HOME.id);
  });

  it("says when the phone could not read everything written for it", async () => {
    const { sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    jest.spyOn(noteMocks.notes.of(HOME.id), "readable").mockResolvedValue(false);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByTestId("source-sign-out"));
    expect(sources.signOut).not.toHaveBeenCalled();
    expect(screen.getByText(/^This phone couldn't read everything you wrote, so some of it may not have been sent\./)).toBeTruthy();
    noteMocks.reset();
  });

  it("counts a note the source has not got, and none it has", async () => {
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    const text = { title: "Idea", body: "typed on a train", files: [] };
    await noteMocks.notes.of(HOME.id).put({ key: "n1", text, updatedAt: 1, unsent: true });
    await noteMocks.notes.of(HOME.id).put({ key: "n2", text, updatedAt: 1 });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await waitFor(async () => {
      await fireEvent.press(screen.getByTestId("source-sign-out"));
      expect(screen.getByText(/^Not sent yet: text in 1 note\. Signing out deletes it from this phone\./)).toBeTruthy();
    });
    await fireEvent.press(screen.getByRole("button", { name: "Stay signed in" }));
    noteMocks.reset();
  });

  it("confirms before removing, saying so", async () => {
    const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    expect(sources.remove).not.toHaveBeenCalled();
    expect(screen.getByRole("header", { name: "Remove Home from this phone?" })).toBeTruthy();
    expect(screen.getByText("Home is cz.local:8080. Nothing on it changes.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(sources.remove).not.toHaveBeenCalled();
    sources.remove.mockRejectedValueOnce(new PlainError("Storage is locked"));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(await screen.findByText("Storage is locked.")).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalledWith("Storage is locked");
    expect(screen.getByRole("header", { name: "Remove Home from this phone?" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("confirm-cancel"));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Home" }));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Removed from this phone"));
    expect(sources.remove).toHaveBeenCalledWith(HOME.id);
  });

  it("renames a source when the name changes, not when it doesn't", async () => {
    const { sources, Wrapper } = shellOf([HOME]);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    const field = screen.getByLabelText("Name of cz.local:8080");
    await fireEvent(field, "endEditing");
    expect(sources.rename).not.toHaveBeenCalled();
    await fireEvent.changeText(field, "Homelab");
    await fireEvent(field, "endEditing");
    expect(sources.rename).toHaveBeenCalledWith(HOME.id, "Homelab");
  });

  it("goes back", async () => {
    const { shell, Wrapper } = shellOf([]);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });
});
