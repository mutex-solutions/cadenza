import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ASK_AGAIN, placeOfSource } from "../../lib/newPlace";
import { secureStore } from "../../native/secureStore";
import { screenReaderProblems } from "../../test/a11y";
import { noteMocks } from "../../test/noteMocks";
import { aSource, shellOf } from "../../test/shellSources";
import { serverOf } from "../../test/source";
import { NotesPage } from "./NotesPage";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const HOME = aSource("https://home.test", "homelab");
const WORK = aSource("https://work.test", "Work");
const PLACE = "cadenza.new.place";
const syncNow = jest.fn(async () => undefined);

/** The page on a phone with these servers, each signed in at a level, or out. */
async function show(...servers: [typeof HOME, number | "out"][]) {
  const signedIn = servers.filter(([, level]) => level !== "out").map(([s]) => s.id);
  const s = shellOf(
    servers.map(([x]) => x),
    { signedIn, over: { settingsSync: { syncNow } as never } },
  );
  for (const [x, level] of servers) Object.assign(s.sources.conns[x.id]!, { client: serverOf({ access: { level } }).client });
  await render(<NotesPage />, { wrapper: s.Wrapper });
  await act(async () => undefined);
  return s;
}
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const said = (role: "radio" | "header") => screen.getAllByRole(role).map((r) => (r.props.accessibilityLabel ?? r.props.children) as string);
/** What the rows under Agent access say. */
const access = () => screen.getAllByTestId(/^notes-access-/).map((r) => r.props.accessibilityLabel as string);

beforeEach(() => {
  noteMocks.reset();
  syncNow.mockClear();
});

describe("New notes", () => {
  it("starts new notes as Only you until the person chooses otherwise, and remembers it", async () => {
    await show([HOME, 2]);
    expect(screen.getByTestId("notes-start-owner")).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "Agents see titles" }));
    expect(screen.getByTestId("notes-start-level")).toBeChecked();
    expect(noteMocks.flags.get("cadenza.notes.start")).toBe("level");
    // The other devices hear of it now, not at the next start.
    await waitFor(() => expect(syncNow).toHaveBeenCalledTimes(1));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("keeps new notes on this phone only: the choices of who reads them rest, the place is for uploads", async () => {
    noteMocks.flags.set("cadenza.notes.start", "level");
    await show([HOME, 2]);
    expect(said("header")).toEqual(["New notes", "Privacy", "Save notes and uploads to"]);
    await press("notes-on-phone");
    expect(noteMocks.flags.get("cadenza.notes.onPhone")).toBe("1");
    expect(screen.getByTestId("notes-start-owner")).toBeChecked();
    expect(screen.getByTestId("notes-start-owner")).toBeDisabled();
    expect(screen.getByTestId("notes-start-level")).toBeDisabled();
    expect(said("header")).toEqual(["New notes", "Privacy", "Save uploads to"]);
    await press("notes-on-phone");
    expect(noteMocks.flags.has("cadenza.notes.onPhone")).toBe(false);
    // What was chosen before is back.
    expect(screen.getByTestId("notes-start-level")).toBeChecked();
  });

  it("leads to the level of the only server, and says what notes get at it", async () => {
    const { shell } = await show([HOME, 4]);
    expect(said("radio")).toEqual(["Only you", "Agents read them", "Ask every time", "homelab"]);
    expect(access()).toEqual(["Agent access, Everything"]);
    await press(`notes-access-${HOME.id}`);
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-setting", source: HOME.id, page: "access" } });
  });

  it("answers by each server's name when they differ", async () => {
    await show([HOME, 2], [WORK, 4]);
    expect(said("radio").slice(0, 2)).toEqual(["Only you", "Varies by server"]);
    expect(access()).toEqual(["homelab, Agents see titles", "Work, Agents read them"]);
    // The server chosen for new notes answers for all of them; the rows then say its levels.
    await press(`new-place-${WORK.id}`);
    expect(noteMocks.flags.get(PLACE)).toBe(placeOfSource(WORK.id));
    expect(said("radio").slice(0, 2)).toEqual(["Only you", "Agents read them"]);
    expect(access()).toEqual(["homelab, Same computer", "Work, Everything"]);
    await press("new-place-ask");
    expect(noteMocks.flags.has(PLACE)).toBe(false);
    expect(said("radio")[1]).toBe("Varies by server");
  });

  it("keeps a chosen server that is signed out, says so, and lets the person choose another", async () => {
    noteMocks.flags.set(PLACE, placeOfSource(WORK.id));
    await show([HOME, 2], [WORK, "out"]);
    expect(said("radio")).toEqual(["Only you", "Varies by server", "Ask every time", "homelab", "Work. Signed out. Ask every time"]);
    expect(access()).toEqual(["homelab, Agents see titles", "Work, Signed out"]);
    expect(screen.queryByRole("button", { name: "Work, Signed out" })).toBeNull();
    expect(screen.getByTestId(`new-place-${WORK.id}`)).toBeChecked();
    await press(`new-place-${HOME.id}`);
    // It keeps its row until the page is left, but can't be chosen again.
    expect(screen.getByTestId(`new-place-${WORK.id}`)).toBeDisabled();
    expect(said("radio")[1]).toBe("Agents see titles");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers no signed-out server that was not chosen", async () => {
    await show([HOME, 2], [WORK, "out"]);
    expect(said("radio")).toEqual(["Only you", "Agents see titles", "Ask every time", "homelab"]);
  });

  it("asks again after the chosen server was removed", async () => {
    noteMocks.flags.set(PLACE, ASK_AGAIN);
    await show([HOME, 2]);
    expect(screen.getByTestId("new-place-ask")).toBeChecked();
  });

  it("needs no server: nothing is asked about where they go", async () => {
    await show();
    expect(said("radio")).toEqual(["Only you", "Varies by server"]);
    expect(screen.queryAllByTestId(/^notes-access-/)).toEqual([]);
  });

  it("goes back to the choice that is kept when the new one can't be saved", async () => {
    const { shell } = await show([HOME, 2], [WORK, 2]);
    jest.spyOn(secureStore, "setItemAsync").mockRejectedValueOnce(new Error("locked"));
    await press(`new-place-${WORK.id}`);
    await waitFor(() => expect(screen.getByTestId("new-place-ask")).toBeChecked());
    expect(shell.toast).toHaveBeenCalled();
  });
});

it("distinguishes matching names in access and the default destination", async () => {
  await show([HOME, 2], [{ ...WORK, name: HOME.name }, 2]);
  expect(access()[0]).toContain("home.test");
  expect(screen.getByRole("radio", { name: /homelab.*work.test/ })).toBeTruthy();
});
