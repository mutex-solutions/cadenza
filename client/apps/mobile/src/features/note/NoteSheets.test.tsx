import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
import { MoveNoteSheet } from "./NoteSheets";

jest.mock("../../native/notePrefs", () => ({ notePrefs: { start: async () => "owner" } }));

it("moves the note to no other source when the one picked goes, also with one left", async () => {
  const list = ["Home", "Studio"].map((name, i) => ({ id: name, name, url: `http://${name}.test`, addedAt: i }));
  const conns = Object.fromEntries(
    list.map((s) => [s.id, { source: s, signedIn: true, client: fakeClient({ access: () => ({ level: 2 }) }) }]),
  );
  const onMove = jest.fn(async (_to: string, _onlyYou: boolean) => undefined);
  const sheet = (visible: boolean) => <MoveNoteSheet visible={visible} onClose={jest.fn()} onMove={onMove} />;
  const shell = (n: number) => fakeShell({ sources: { list: list.slice(0, n), conns } as never });
  const view = await renderInApp(sheet(true), { shell: shell(2) });
  await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
  await view.rerender(inApp(sheet(true), { shell: shell(1) }));
  expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
  expect(screen.getByText("Choose a server.")).toBeTruthy();
  expect(screen.getByTestId("note-move-go")).toBeDisabled();
  expect(screen.getByTestId("note-move-only-you")).toBeDisabled();
  await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
  await fireEvent.press(screen.getByTestId("note-move-go"));
  await waitFor(() => expect(onMove).toHaveBeenCalledWith("Home", false));
});

it("starts with the only source again when it is opened anew", async () => {
  const list = ["Home", "Studio"].map((name, i) => ({ id: name, name, url: `http://${name}.test`, addedAt: i }));
  const conns = Object.fromEntries(
    list.map((s) => [s.id, { source: s, signedIn: true, client: fakeClient({ access: () => ({ level: 2 }) }) }]),
  );
  const sheet = (visible: boolean) => <MoveNoteSheet visible={visible} onClose={jest.fn()} onMove={jest.fn(async () => undefined)} />;
  const shell = (n: number) => fakeShell({ sources: { list: list.slice(0, n), conns } as never });
  const view = await renderInApp(sheet(true), { shell: shell(2) });
  await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
  await view.rerender(inApp(sheet(false), { shell: shell(1) }));
  await view.rerender(inApp(sheet(true), { shell: shell(1) }));
  expect(screen.queryByText("Choose a server.")).toBeNull();
  expect(screen.getByTestId("note-move-go")).toBeEnabled();
});

describe("the source a note moves to", () => {
  const all = ["New", "Home", "Studio"].map((name, i) => ({ id: name, name, url: `http://${name}.test`, addedAt: i }));
  const onMove = jest.fn(async (_to: string, _onlyYou: boolean) => undefined);
  /** The sheet with these signed in. */
  const withSources = (...names: string[]) => {
    const list = all.filter((s) => names.includes(s.name));
    const conns = Object.fromEntries(
      list.map((s) => [s.id, { source: s, signedIn: true, client: fakeClient({ access: () => ({ level: 2 }) }) }]),
    );
    return [
      <MoveNoteSheet key="move" visible onClose={jest.fn()} onMove={onMove} />,
      { shell: fakeShell({ sources: { list, conns } as never }) },
    ] as const;
  };

  it("is asked for again after the one picked signed out, also when it is back", async () => {
    onMove.mockClear();
    const view = await renderInApp(...withSources("Home", "Studio"));
    await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
    await view.rerender(inApp(...withSources("Home")));
    await view.rerender(inApp(...withSources("Home", "Studio")));
    expect(screen.getByRole("radio", { name: "Studio" })).not.toBeChecked();
    expect(screen.getByTestId("note-move-go")).toBeDisabled();
    await fireEvent.press(screen.getByTestId("note-move-go"));
    expect(onMove).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
    await fireEvent.press(screen.getByTestId("note-move-go"));
    await waitFor(() => expect(onMove).toHaveBeenCalledWith("Studio", false));
  });

  it("is not the one left when none was picked yet", async () => {
    const view = await renderInApp(...withSources("Home", "Studio"));
    await view.rerender(inApp(...withSources("Home")));
    expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
    expect(screen.getByText("Choose a server.")).toBeTruthy();
    expect(screen.getByTestId("note-move-go")).toBeDisabled();
  });

  it("stays the only one there was when another comes before it", async () => {
    const view = await renderInApp(...withSources("Home"));
    await view.rerender(inApp(...withSources("New", "Home")));
    expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
    expect(screen.getByTestId("note-move-go")).toBeEnabled();
  });
});
