import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { AppState } from "react-native";
import { savePlace } from "../../native/newPlace";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, fakeSync } from "../../test/artifact";
import { aSource, shellOf } from "../../test/shellSources";
import { CanvasPage } from "./CanvasPage";
import { unsavedCanvases } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));
jest.mock("../../native/newPlace", () => ({ savePlace: jest.fn() }));
// These sources are older servers: the page asks, hears of no notes, and shows the draft with Publish.
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));

const HOME = aSource("https://home.test", "Home");
const WORK = aSource("https://work.test", "Work");
const LAB = aSource("https://lab.test", "Lab");

type Handlers = Parameters<typeof fakeClient>[0];

/** A source that keeps one draft. */
function server(over: Handlers = {}) {
  let draft: object = {};
  return fakeClient({
    drafts: () => ({ drafts: [], revisions: true }),
    draft: () => draft,
    "draft-save": (o) => {
      const b = (o as { body: { id?: string; new_id?: string } }).body;
      const id = b.id ?? b.new_id;
      draft = { ...b, id, revision: 1 };
      return { id, updated_at: 1, revision: 1 };
    },
    "draft-discard": () => undefined,
    access: () => ({ level: 2, new_readers: 0 }),
    ...over,
  });
}

function setup(o: { signedIn?: string[]; duplicate?: boolean | "signed-out"; work?: Handlers; home?: Handlers } = {}) {
  const named = (x: typeof HOME, twin: boolean) => (twin ? { ...x, name: HOME.name } : x);
  const list = [HOME, named(WORK, o.duplicate === true), named(LAB, o.duplicate === "signed-out")];
  const s = shellOf(list, { signedIn: o.signedIn ?? [HOME.id, WORK.id] });
  const home = server(o.home);
  const work = server(o.work);
  const conns = s.shell.sources.conns as unknown as Record<string, object>;
  Object.assign(conns[HOME.id]!, { client: home, sync: fakeSync() });
  Object.assign(conns[WORK.id]!, { client: work, sync: fakeSync() });
  return { ...s, home, work };
}

const type = (text: string) => fireEvent.changeText(screen.getByTestId("canvas-body"), text);
const saves = (c: ReturnType<typeof fakeClient>) =>
  c.call.mock.calls.filter(([n]) => n === "draft-save").map(([, o]) => o as { body: object });

async function chooseWork() {
  await fireEvent.press(screen.getByRole("button", { name: "Keep this note in, Home" }));
  await fireEvent.press(screen.getByTestId(`canvas-place-${WORK.id}`));
}

describe("where a canvas lives", () => {
  const appState = AppState.currentState;
  beforeEach(() => {
    AppState.currentState = "active";
    jest.useFakeTimers();
    jest.mocked(savePlace).mockClear();
  });
  afterEach(() => {
    unsavedCanvases.forget();
    AppState.currentState = appState;
    jest.useRealTimers();
  });

  it("is only shown while one source is signed in", async () => {
    const s = setup({ signedIn: [HOME.id] });
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    expect(screen.getByTestId("canvas-body")).toBeTruthy();
    expect(screen.getByText("In Home")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Keep this note in/ })).toBeNull();
  });

  it("is shown, with the signed-in sources to choose from", async () => {
    const s = setup();
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    expect(screen.getByText("In Home")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("canvas-place"));
    expect(screen.getAllByRole("radio").map((r) => [r.props.accessibilityLabel, r.props.accessibilityState.checked])).toEqual([
      ["Home", true],
      ["Work", false],
    ]);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("changes before anything is written, for this canvas only, sending nothing", async () => {
    const s = setup();
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await chooseWork();
    await waitFor(() =>
      expect(s.shell.nav).toHaveBeenCalledWith({ type: "replace", screen: { name: "canvas", source: WORK.id, draft: undefined } }),
    );
    expect(savePlace).not.toHaveBeenCalled();
    expect(saves(s.home)).toEqual([]);
    expect(saves(s.work)).toEqual([]);
    expect(s.shell.toast).not.toHaveBeenCalled();
  });

  it("changes while writing: the text goes along, and no draft stays behind", async () => {
    const s = setup();
    const view = await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await type("Hello");
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    expect(saves(s.home)).toHaveLength(1);
    await type("Hello there");
    await chooseWork();
    await waitFor(() => expect(s.shell.nav).toHaveBeenCalled());
    const [sent] = saves(s.work) as { body: { new_id: string; body: string } }[];
    expect(sent?.body.body).toBe("Hello there");
    expect(s.shell.nav).toHaveBeenCalledWith({ type: "replace", screen: { name: "canvas", source: WORK.id, draft: sent?.body.new_id } });
    expect(s.home.call).toHaveBeenCalledWith("draft-discard", expect.anything());
    expect(s.shell.toast).toHaveBeenCalledWith("Moved to Work. Still private.");
    // The editor that moved must not save the text here again as it closes.
    await view.rerender(<CanvasPage source={WORK.id} draftId={sent?.body.new_id} />);
    expect(await screen.findByDisplayValue("Hello there")).toBeTruthy();
    expect(screen.getByText("In Work")).toBeTruthy();
    expect(saves(s.home)).toHaveLength(1);
  });

  it("moves a saved draft off the rows kept on the phone", async () => {
    const draft = () => ({ id: "d1", title: "Plan", body: "Hello", files: [], revision: 1 });
    const s = setup({ home: { draft } });
    const gone = jest.fn(async (_id: string) => undefined);
    Object.assign(s.shell.sources.conns[HOME.id]!, { drafts: { gone } });
    await render(<CanvasPage source={HOME.id} draftId="d1" />, { wrapper: s.Wrapper });
    await screen.findByDisplayValue("Hello");
    await chooseWork();
    await waitFor(() => expect(gone).toHaveBeenCalledWith("d1"));
  });

  it("leaves no draft behind when the phone went to the background during the move", async () => {
    const arrive: Record<string, (v: object) => void> = {};
    const held = (where: string) => (o: unknown) => {
      const { id, new_id } = (o as { body: { id?: string; new_id?: string } }).body;
      return new Promise((r) => (arrive[where] = () => r({ id: id ?? new_id, updated_at: 1, revision: 1 })));
    };
    const s = setup({
      work: { "draft-save": held("work") },
      home: { "draft-save": held("home"), draft: () => ({ id: "d", title: "", body: "Hello", files: [], revision: 1 }) },
    });
    const listen = jest.mocked(AppState.addEventListener);
    listen.mockClear();
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await type("Hello");
    await chooseWork();
    await waitFor(() => expect(saves(s.work)).toHaveLength(1));
    // The text is kept here too, in case the phone ends the app.
    await act(async () => listen.mock.calls.forEach(([, f]) => f("background")));
    await waitFor(() => expect(saves(s.home)).toHaveLength(1));
    await act(async () => arrive.work?.({}));
    expect(s.shell.toast).not.toHaveBeenCalled();
    await act(async () => arrive.home?.({}));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Moved to Work. Still private."));
    const [kept] = saves(s.home) as { body: { new_id: string } }[];
    expect(s.home.call).toHaveBeenCalledWith("draft-discard", expect.objectContaining({ params: { id: kept?.body.new_id } }));
  });

  it("says to look first when the draft left behind may hold another text", async () => {
    const s = setup();
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await type("Hello");
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    const mine = s.home.call.getMockImplementation();
    s.home.call.mockImplementation((async (n: string, o: unknown) =>
      n === "draft" ? { id: "d", title: "", body: "From the browser", files: [], revision: 2 } : mine?.(n as never, o as never)) as never);
    await chooseWork();
    await waitFor(() =>
      expect(s.shell.toast).toHaveBeenCalledWith(
        "Moved to Work. A draft may still be in Home, maybe with other text: check it before you discard it.",
      ),
    );
    expect(s.home.call).not.toHaveBeenCalledWith("draft-discard", expect.anything());
  });

  it("stays, with its text and a reason, when the other source refuses", async () => {
    const s = setup({
      work: {
        "draft-save": () => {
          throw new ApiError("storage_full", "Work is full", 507);
        },
      },
    });
    await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await type("Hello");
    await chooseWork();
    expect(await screen.findByText(/^Not moved to Work\. Work is full\./)).toBeTruthy();
    expect(screen.getByDisplayValue("Hello")).toBeTruthy();
    expect(screen.getByText("In Home")).toBeTruthy();
    expect(s.shell.nav).not.toHaveBeenCalled();
    // The save that was due when the move began still happens.
    await waitFor(() => expect(saves(s.home)).toHaveLength(1));
  });

  it("is ended by leaving the editor: the text is saved where it was", async () => {
    let arrive: (v: object) => void = () => undefined;
    const s = setup({ work: { "draft-save": () => new Promise((r) => (arrive = r)) } });
    const view = await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
    await type("Hello");
    await chooseWork();
    expect(await screen.findByText("Moving…")).toBeTruthy();
    await waitFor(() => expect(saves(s.work)).toHaveLength(1));
    await view.unmount();
    await act(async () => arrive({ id: "d_w", updated_at: 1, revision: 1 }));
    expect(saves(s.home)).toHaveLength(1);
    expect(s.shell.nav).not.toHaveBeenCalled();
  });

  it("is only shown for a published canvas", async () => {
    const s = setup({
      home: {
        "thread-view": () => ({ thread: { title: "Plan" }, posts: [{ seq: 1, summary: "v1", attachments: [] }] }),
        "artifact-access": () => ({}),
      },
    });
    await render(<CanvasPage source={HOME.id} artifactId="t1" />, { wrapper: s.Wrapper });
    await screen.findByDisplayValue("v1");
    expect(screen.getByText("In Home")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Keep this note in/ })).toBeNull();
  });
});

it("keeps the address with an older server's closed destination", async () => {
  const s = setup({ duplicate: true });
  await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
  expect((await screen.findByTestId("canvas-place")).props.accessibilityLabel).toContain("home.test");
});

it("shows the address under the closed destination and in the choices when the other Home is signed out", async () => {
  const s = setup({ duplicate: "signed-out" });
  await render(<CanvasPage source={HOME.id} />, { wrapper: s.Wrapper });
  const chip = await screen.findByTestId("canvas-place");
  expect(within(chip).getByText(/home\.test/)).toBeTruthy();
  await fireEvent.press(chip);
  expect(screen.getByRole("radio", { name: "Home, home.test" })).toBeChecked();
  expect(screen.getByRole("radio", { name: "Work" })).toBeTruthy();
});
