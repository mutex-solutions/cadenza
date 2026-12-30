import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { SYNC_OFF } from "@cadenza/app-state";
import type { Shell } from "../../app/shell";
import { placeOfSource } from "../../lib/newPlace";
import { colorsFor } from "../../lib/palette";
import { systemLimit } from "../../native/notifications";
import { screenReaderProblems } from "../../test/a11y";
import { noteMocks } from "../../test/noteMocks";
import { screenReaderOn } from "../../test/reader";
import { aSource, shellOf } from "../../test/shellSources";
import { serverOf } from "../../test/source";
import { SettingsScreen } from "./SettingsScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../../native/notifications", () => ({ systemLimit: jest.fn() }));
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.3.16", nativeBuildVersion: "1000032" }));

const HOME = aSource("http://cz.local", "homelab");
const WORK = aSource("https://work.example", "Work");
const offline = new ApiError("offline", "Can't reach the server", 0);

/** Many artifacts, and no limit on what they take. */
const NEARLY = { artifacts: 480, max_artifacts: 500, bytes: 1024 ** 3, max_bytes: 0 };

/** What a server on this version answers. */
const server = (mode: "local" | "public", level: number) => ({
  version: { mode, server: "0.3.16", share_hosts: true, legal: {} },
  access: { level },
  me: { owner_id: "o", role: "owner", email: "mai@example.com" },
  "trusted-devices": { devices: [{ id: "d1" }, { id: "d2" }] },
  "signin-devices": { devices: [{ id: "d1" }, { id: "d2" }] },
  machines: { machines: [{ id: "m1" }] },
  "share-hosts": { hosts: [{ name: "Mutex" }] },
  usage: { artifacts: 1, max_artifacts: 0, bytes: 1_288_490_189, max_bytes: 0 },
});

async function show(
  list: (typeof HOME)[],
  signedIn: (typeof HOME)[],
  o: {
    answers?: Record<string, Record<string, unknown>>;
    over?: Partial<Shell>;
    at?: number;
    notifies?: (typeof HOME)[];
    movedTo?: Record<string, string>;
  } = {},
) {
  const s = shellOf(list, { signedIn: signedIn.map((x) => x.id), over: o.over });
  Object.assign(s.sources, { modes: { [HOME.id]: "Local", [WORK.id]: "Public" }, movedTo: o.movedTo });
  Object.assign(s.shell.store, {
    notifyKept: async (id: string) => ({ record: o.notifies?.some((x) => x.id === id) ? "registered" : null, answer: null }),
  });
  for (const x of list) {
    const answers = o.answers?.[x.id] ?? server(x === WORK ? "public" : "local", 2);
    Object.assign(s.sources.conns[x.id]!, { client: serverOf(answers).client });
  }
  await render(<SettingsScreen at={o.at} />, { wrapper: s.Wrapper });
  await act(async () => undefined);
  return s;
}
const names = () => screen.getAllByRole("button").map((b) => b.props.accessibilityLabel as string);
const moves = (shell: { nav: unknown }) => jest.mocked(shell.nav as Shell["nav"]).mock.calls.map(([a]) => a);

beforeEach(() => {
  noteMocks.reset();
  jest.mocked(systemLimit).mockResolvedValue(null);
});

describe("Settings", () => {
  it("shows the rows of the only server in its place, and nothing to choose a server by", async () => {
    await show([HOME], [HOME], { notifies: [HOME] });
    expect(names()).toEqual([
      "Back",
      "Notifications, On",
      "Appearance, System",
      "New notes, Only you",
      "Agent access, Same computer",
      "Devices, 3",
      "Sharing, Mutex",
      expect.stringMatching(/^Server, 1\.2\sGB$/),
      "Settings sync, Off",
      "Add server",
      "About, 0.3.16",
      "Sign out",
      "Remove from this phone",
    ]);
    expect(screen.getByRole("header", { name: "homelab" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("warns on the first page: a device waits, the publishing server is gone, a limit is nearly used up", async () => {
    const answers = {
      ...server("local", 2),
      "trusted-device-requests": { requests: [{ id: "r1" }] },
      "share-hosts": { hosts: [{ name: "Mutex", disconnected: true }] },
      usage: NEARLY,
    };
    await show([HOME], [HOME], { answers: { [HOME.id]: answers } });
    const red = { color: colorsFor("light", null).colors.danger };
    for (const said of ["1 waiting", "Disconnected", "Almost full"]) expect(screen.getByText(said)).toHaveStyle(red);
  });

  it.each([
    ["Almost full", NEARLY],
    ["Almost full", { artifacts: 1, max_artifacts: 500, bytes: 9 * 1024 ** 3, max_bytes: 10 * 1024 ** 3 }],
    ["Almost full", { artifacts: 480, max_artifacts: 500, bytes: 9 * 1024 ** 3, max_bytes: 10 * 1024 ** 3 }],
    ["Full", { artifacts: 1, max_artifacts: 500, bytes: 10 * 1024 ** 3, max_bytes: 10 * 1024 ** 3 }],
    ["Full", { artifacts: 500, max_artifacts: 500, bytes: 1024 ** 3, max_bytes: 0 }],
  ])("says %s of a limit in words, not with the size of the files: %j", async (says, usage) => {
    await show([HOME], [HOME], { answers: { [HOME.id]: { ...server("local", 2), usage } } });
    expect(screen.getByRole("button", { name: `Server, ${says}` })).toBeTruthy();
    expect(screen.queryByText(/GB/)).toBeNull();
  });

  it.each([
    ["1 waiting", {}],
    ["Disconnected", { "trusted-device-requests": { requests: [] } }],
    ["Almost full", { "trusted-device-requests": { requests: [] }, "share-hosts": { hosts: [] } }],
  ])("warns beside the server's name when there are several: %s", async (says, over) => {
    const troubled = {
      ...server("local", 2),
      "trusted-device-requests": { requests: [{ id: "r1" }] },
      "share-hosts": { hosts: [{ name: "Mutex", disconnected: true }] },
      usage: NEARLY,
      ...over,
    };
    await show([HOME, WORK], [HOME, WORK], { answers: { [HOME.id]: troubled } });
    expect(names().slice(4, 6)).toEqual([`homelab, ${says}`, "Work, Public"]);
    expect(screen.getByText(says)).toHaveStyle({ color: colorsFor("light", null).colors.danger });
  });

  it("has the account of the only server when it is public", async () => {
    await show([WORK], [WORK]);
    expect(names().slice(4, 6)).toEqual(["Account, mai@example.com", "Agent access, Same computer"]);
  });

  it("lists several servers, each with what it is or that it is signed out", async () => {
    const { shell } = await show([HOME, WORK], [HOME]);
    expect(names().slice(1)).toEqual([
      "Notifications, Off",
      "Appearance, System",
      "New notes, Only you",
      "homelab, Local",
      "Work, Signed out",
      "Settings sync, Off",
      "Add server",
      "About, 0.3.16",
    ]);
    expect(screen.getByRole("header", { name: "Servers" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId(`source-${WORK.id}`));
    expect(moves(shell).at(-1)).toEqual({ type: "push", screen: { name: "source-settings", source: WORK.id } });
  });

  it("says where the only server moved, and Moved in the list of several", async () => {
    const movedTo = { [HOME.id]: "https://notes.example.com" };
    const one = await show([HOME], [HOME], { movedTo });
    expect(screen.getByText("This server moved to notes.example.com.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Use this address" }));
    expect(moves(one.shell).at(-1)).toEqual({ type: "push", screen: { name: "add-source", url: HOME.url, trusted: true } });
    await screen.unmount();
    await show([HOME, WORK], [HOME, WORK], { movedTo });
    expect(names()).toEqual(expect.arrayContaining(["homelab, Moved", "Work, Public"]));
    expect(screen.queryByText(/moved to/)).toBeNull();
  });

  it("lists the only server too once it is signed out: its page signs in and removes it", async () => {
    await show([HOME], []);
    expect(names().slice(4, 5)).toEqual(["homelab, Signed out"]);
    expect(screen.queryByTestId("source-sign-out")).toBeNull();
  });

  it("works without any server", async () => {
    await show([], []);
    expect(names().slice(1)).toEqual([
      "Notifications, Off",
      "Appearance, System",
      "New notes, Only you",
      "Settings sync, Off",
      "Add server",
      "About, 0.3.16",
    ]);
  });

  it.each([
    [2, "Agents see titles"],
    [4, "Agents read them"],
  ])("says at level %i what agents get of a note", async (level, says) => {
    noteMocks.flags.set("cadenza.notes.start", "level");
    await show([HOME], [HOME], { answers: { [HOME.id]: server("local", level) } });
    expect(screen.getByRole("button", { name: `New notes, ${says}` })).toBeTruthy();
  });

  it("says Varies by server, the chosen server's answer, and Only you for notes on this phone only", async () => {
    noteMocks.flags.set("cadenza.notes.start", "level");
    const answers = { [HOME.id]: server("local", 2), [WORK.id]: server("public", 4) };
    await show([HOME, WORK], [HOME, WORK], { answers });
    expect(screen.getByRole("button", { name: "New notes, Varies by server" })).toBeTruthy();
    await screen.unmount();
    noteMocks.flags.set("cadenza.new.place", placeOfSource(WORK.id));
    await show([HOME, WORK], [HOME, WORK], { answers });
    expect(screen.getByRole("button", { name: "New notes, Agents read them" })).toBeTruthy();
    await screen.unmount();
    noteMocks.flags.set("cadenza.notes.onPhone", "1");
    await show([HOME, WORK], [HOME, WORK], { answers });
    expect(screen.getByRole("button", { name: "New notes, Only you" })).toBeTruthy();
  });

  it("says whether settings sync is on, and that it is paused while its server is signed out", async () => {
    const sync = (through: string) => ({ settingsSync: { choice: { ...SYNC_OFF, on: true, through, joined: true } } }) as Partial<Shell>;
    await show([HOME, WORK], [HOME], { over: sync(HOME.url) });
    expect(screen.getByRole("button", { name: "Settings sync, On" })).toBeTruthy();
    await screen.unmount();
    await show([HOME, WORK], [HOME], { over: sync(WORK.url) });
    expect(screen.getByRole("button", { name: "Settings sync, Paused" })).toBeTruthy();
  });

  it("keeps every row, without a value, while the server can't be reached", async () => {
    const down = Object.fromEntries(Object.keys(server("local", 2)).map((k) => [k, offline]));
    await show([HOME], [HOME], { answers: { [HOME.id]: down } });
    expect(names().slice(4, 8)).toEqual(["Agent access", "Devices", "Sharing", "Server"]);
    expect(screen.queryByText(/Can't reach/)).toBeNull();
  });

  it("keeps the rows of an older server that doesn't answer all", async () => {
    const old = {
      version: { mode: "local" },
      access: { level: 3 },
      me: {},
      machines: { machines: [] },
      "trusted-devices": { devices: [] },
    };
    const gone = new ApiError("not_found", "no such API call", 404);
    await show([HOME], [HOME], { answers: { [HOME.id]: { ...old, "share-hosts": gone, usage: gone } } });
    expect(names().slice(4, 8)).toEqual(["Agent access, Agents' work", "Devices, 0", "Sharing", "Server"]);
  });

  it("keeps the place for Back when a row leads on", async () => {
    const { shell } = await show([HOME], [HOME], { at: 420 });
    const list = screen.getByTestId("settings");
    expect(list.props.contentOffset).toEqual({ x: 0, y: 420 });
    await fireEvent.scroll(list, { nativeEvent: { contentOffset: { x: 0, y: 610 } } });
    await fireEvent.press(screen.getByTestId("row-about"));
    expect(moves(shell)).toEqual([
      { type: "replace", screen: { name: "settings", at: 610 } },
      { type: "push", screen: { name: "setting", page: "about" } },
    ]);
  });

  it.each([
    ["row-notifications", { name: "notifications" }],
    ["row-appearance", { name: "setting", page: "appearance" }],
    ["row-notes", { name: "setting", page: "notes" }],
    ["row-access", { name: "source-setting", source: HOME.id, page: "access" }],
    ["row-devices", { name: "source-setting", source: HOME.id, page: "devices" }],
    ["row-sharing", { name: "source-setting", source: HOME.id, page: "sharing" }],
    ["row-server", { name: "source-setting", source: HOME.id, page: "server" }],
    ["row-sync", { name: "setting", page: "sync" }],
    ["row-add-source", { name: "add-source" }],
  ])("opens %s", async (id, to) => {
    const { shell } = await show([HOME], [HOME]);
    await fireEvent.press(screen.getByTestId(id));
    expect(moves(shell).at(-1)).toEqual({ type: "push", screen: to });
  });

  it("moves a screen reader to its title, and goes back", async () => {
    const reader = screenReaderOn();
    const { shell } = await show([HOME], [HOME]);
    expect(await reader.focused()).toEqual(["Settings"]);
    reader.off();
    await fireEvent.press(screen.getByTestId("back"));
    expect(moves(shell)).toEqual([{ type: "pop" }]);
  });
});

it("names duplicate servers by address even when one is signed out", async () => {
  await show([HOME, { ...WORK, name: HOME.name }], [HOME]);
  expect(screen.getByTestId(`source-${HOME.id}`).props.accessibilityLabel).toContain("cz.local");
});
