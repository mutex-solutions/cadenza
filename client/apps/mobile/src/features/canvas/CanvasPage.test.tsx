import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient } from "@cadenza/app-transport";
import { fakeSync } from "../../test/artifact";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { aSource, shellOf } from "../../test/shellSources";
import { CanvasPage } from "./CanvasPage";
import { unsavedCanvases } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));
jest.mock("../../native/newPlace", () => ({ savePlace: jest.fn() }));

const HOME = aSource("https://home.test", "Home");

/** A source that answers as the 0.3.5 server does; `features` is what its version names. */
function setup(features: string[] | "unreachable") {
  const server = noteServer((call) => {
    if (call.path === "/api/v1/version")
      return features === "unreachable" ? { status: 502, body: {} } : { body: { version: "0.3.4", features } };
    if (call.path.endsWith("/access")) return { body: { level: 2, new_readers: 0, readers: 0 } };
    return undefined;
  });
  const s = shellOf([HOME], { signedIn: [HOME.id] });
  Object.assign((s.shell.sources.conns as unknown as Record<string, object>)[HOME.id]!, {
    client: createClient({ fetch: server.fetch }),
    sync: { ...fakeSync(), getState: () => ({ connection: "live", threads: {}, unavailable: {} }) },
  });
  return { ...s, server };
}

const publishes = (s: ReturnType<typeof setup>) => s.server.calls.filter((c) => c.path.endsWith("/publish"));

describe("CanvasPage", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    notePage.reset();
    noteMocks.reset();
  });
  afterEach(() => {
    unsavedCanvases.forget();
    jest.useRealTimers();
  });

  it.each<[string, string[] | "unreachable"]>([
    ["a server from before notes", ["editing"]],
    ["a server that can't be asked and never said it has notes", "unreachable"],
  ])("keeps the draft and Publish for %s, and never asks it to keep a version", async (_name, features) => {
    const s = setup(features);
    const view = await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await fireEvent.changeText(await screen.findByTestId("canvas-body"), "Hello");
    await act(async () => jest.advanceTimersByTimeAsync(SAVE_AFTER_MS));
    expect(screen.getByTestId("canvas-publish")).toBeTruthy();
    expect(screen.queryByTestId("note-status")).toBeNull();
    if (features !== "unreachable") {
      await waitFor(() => expect(s.server.saves()).toHaveLength(1));
      expect(s.server.saves()[0]).not.toHaveProperty("live");
    }
    await view.unmount();
    await act(async () => jest.advanceTimersByTimeAsync(SAVE_AFTER_MS));
    expect(publishes(s).filter((c) => c.query.get("keep"))).toEqual([]);
    expect(s.server.saves().filter((b) => b.live)).toEqual([]);
  });

  it("shows the note page on a server with notes, and again later when that server can't be asked", async () => {
    const s = setup(["editing", "notes"]);
    const first = await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    expect(await screen.findByTestId("note-status")).toBeTruthy();
    expect(screen.queryByTestId("canvas-publish")).toBeNull();
    await first.unmount();

    s.server.state.down = true;
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    expect(await screen.findByTestId("note-status")).toBeTruthy();
  });

  it("opens a note that waits on this phone also when its source went back to an older server", async () => {
    const s = setup(["editing"]);
    const text = { title: "Trip", body: "pack", files: [] };
    await noteMocks.notes.of(HOME.id).put({ key: "n1", text, updatedAt: 1, unsent: true, state: { newId: "x", revision: 0, base: text } });
    await render(<CanvasPage source={HOME.id} noteKey="n1" />, { wrapper: s.Wrapper });
    await waitFor(() => expect(notePage.text).toBe("Trip\npack"));
    expect(await screen.findByText(/older than 0.3.5/)).toBeTruthy();
    expect(s.server.saves()).toEqual([]);
  });
});
