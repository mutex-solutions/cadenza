/** The lists of one source's keys, its computers, the way back, and the group in the library. */
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { BackHandler, Platform, StyleSheet } from "react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { KeyStub } from "@cadenza/key-card/test/stub";
import { aRun, fakeAppState, InKeySource, KEY_SERVER, keyServer } from "./test/keyServer";
import { noteMocks } from "../../test/noteMocks";
import { aSource, shellOf } from "../../test/shellSources";
import { textAt } from "../../test/textSize";
import { KeysInLibrary } from "./KeysInLibrary";
import { KeySettings } from "./KeySettings";

jest.mock(
  "../../native/secureStore",
  () => jest.requireActual<typeof import("../../test/noteMocks")>("../../test/noteMocks").secureStoreModule,
);

type Server = ReturnType<typeof keyServer>;
let app: ReturnType<typeof fakeAppState>;
let hardwareBack: Parameters<typeof BackHandler.addEventListener>[1][];

beforeEach(() => {
  noteMocks.reset();
  app = fakeAppState();
  hardwareBack = [];
  jest.spyOn(BackHandler, "addEventListener").mockImplementation((_event, handler) => {
    hardwareBack.push(handler);
    return { remove: () => void (hardwareBack = hardwareBack.filter((h) => h !== handler)) };
  });
});
afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

const inUse = (server: Server, id: string, over: object = {}) => ({
  ...server.row,
  id,
  request: server.row.request.replace(server.row.id, id),
  state: "live",
  given: server.row.asked,
  duration: 900,
  until: server.row.asked + 900,
  ...over,
});

async function open(server: Server, props: { machine?: string } = {}, compared = true) {
  jest.spyOn(Date, "now").mockReturnValue(server.row.asked * 1000);
  if (compared) await server.compare();
  const onBack = jest.fn();
  await render(
    <InKeySource client={server.client}>
      <KeySettings {...props} onBack={onBack} />
    </InKeySource>,
  );
  await act(async () => undefined);
  return onBack;
}
const press = (name: string | RegExp) => fireEvent.press(screen.getByRole("button", { name }));
const tab = (name: string) => fireEvent.press(screen.getByRole("tab", { name }));

async function endingRow(show: (server: Server) => Promise<unknown>, interval: number) {
  const server = keyServer("token");
  const until = server.row.asked + 10;
  Object.assign(server.row, { state: "live", given: until - 900, duration: 900, until });
  jest.useFakeTimers();
  await show(server);
  const stop = { name: "Stop uses of TOKEN" };
  expect(screen.getByRole("button", stop)).toBeTruthy();
  const reads = server.bodies("key-requests").length;
  jest.spyOn(Date, "now").mockReturnValue(until * 1000);
  await act(() => jest.advanceTimersByTimeAsync(interval - 1));
  expect(server.bodies("key-requests")).toHaveLength(reads);
  expect(screen.getByText("Ending")).toBeTruthy();
  expect(screen.getByRole("button", stop)).toBeTruthy();
  server.state.rows = [{ ...server.row, state: "closed", result: "over", closed: until }];
  await act(() => jest.advanceTimersByTimeAsync(1));
  expect(server.bodies("key-requests")).toHaveLength(reads + 1);
  expect(screen.queryByRole("button", stop)).toBeNull();
}

it("says aloud that a computer has another lock than the one compared on this phone, each time it is opened", async () => {
  const server = keyServer("token");
  await server.compare();
  const pins = [...noteMocks.flags].filter(([name]) => name.startsWith("cadenza.key-pin."));
  // The words this phone keeps are of another lock.
  for (const [name, kept] of pins) noteMocks.flags.set(name, kept.replace(/"pub":"../, '"pub":"00'));
  for (let i = 0; i < 2; i++) {
    await open(server, { machine: server.helper.machine }, false);
    expect(screen.getByText(/isn’t the computer you compared here before\. Nothing can be given to it now\./)).toBeTruthy();
    await screen.unmount();
  }
});

describe("the lists", () => {
  it("In use has each key with its time and Stop, and one that wasn't compared here shows only its computer", async () => {
    const server = keyServer("token");
    const mine = Object.assign(server.row, { state: "live", given: server.row.asked, duration: 900, until: server.row.asked + 900 });
    server.state.rows = [mine, inUse(server, "kr_other")];
    await open(server);
    const row = within(screen.getByTestId(`key-row-${mine.id}`));
    expect(row.getByText("TOKEN")).toBeTruthy();
    expect(row.getByText("15 min left")).toBeTruthy();
    // Its signature is of another request.
    const other = within(screen.getByTestId("key-row-kr_other"));
    expect(other.getByText("“Studio”")).toBeTruthy();
    expect(other.queryByText(/TOKEN/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(row.getByRole("button", { name: "Stop uses of TOKEN" }));
    await waitFor(() => expect(screen.queryByTestId(`key-row-${mine.id}`)).toBeNull());
    expect(server.bodies("key-stop")).toEqual([undefined]);
  });

  it("Requests has those that wait first; one opens in its place, and every Back leads to the list", async () => {
    const server = keyServer("token");
    const onBack = await open(server);
    expect(screen.getByText("No key is in use.")).toBeTruthy();
    await tab("Requests");
    await waitFor(() => screen.getByText(/Waiting for you/));
    for (const back of [() => press(/^Back/), () => act(async () => void hardwareBack.at(-1)?.({} as never))]) {
      await press(/^TOKEN/);
      await screen.findByTestId("key-card");
      expect(screen.queryByRole("tab")).toBeNull();
      await back();
      await screen.findByRole("tab", { name: "Requests" });
    }
    expect(onBack).not.toHaveBeenCalled();
    // At a list Android's Back is the app's own.
    expect(hardwareBack).toEqual([]);
    await press(/^Back/);
    expect(onBack).toHaveBeenCalledTimes(1);
  });

  it("keeps Stop in In use until the next read confirms the end", async () => {
    await endingRow(open, 5_000);
    expect(screen.getByText("No key is in use.")).toBeTruthy();
  });

  it("a Stop that didn't work says so, and the key stays in the list", async () => {
    const server = keyServer("token");
    Object.assign(server.row, { state: "live", given: server.row.asked, duration: 900, until: server.row.asked + 900 });
    await open(server);
    server.state.fails["key-stop"] = new ApiError("internal", "The server is busy.", 503);
    await press("Stop uses of TOKEN");
    await screen.findByText(/busy/);
    expect(screen.getByTestId(`key-row-${server.row.id}`)).toBeTruthy();
  });

  it("with large text nothing in a row is cut", async () => {
    const server = keyServer("fill");
    await open(server);
    await tab("Requests");
    textAt(2);
    await act(async () => undefined);
    const row = within(await screen.findByTestId(`key-row-${server.row.id}`));
    for (const text of row.getAllByText(/./)) expect(text.props.numberOfLines).toBeUndefined();
    textAt(1);
  });
});

describe("the computers", () => {
  const states = async (server: Server, compared = true) => {
    await open(server, {}, compared);
    await tab("Computers");
    await fireEvent.press(await screen.findByRole("button", { name: /^“Studio”/ }));
    await screen.findByTestId("key-computer");
  };

  it("a new one is allowed only with its eight words, and those are kept on this phone", async () => {
    const server = keyServer("token");
    server.helper.state = "new";
    await states(server, false);
    const words = ["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"];
    words.forEach((word, i) => expect(screen.getByLabelText(`${i + 1}, ${word}`)).toBeTruthy());
    expect(screen.getByText("Each phone and browser compares once.")).toBeTruthy();
    expect(server.pinNames()).toEqual([]);
    await press("They match, allow");
    await screen.findByText("Allowed computer");
    expect(server.bodies("key-helper-approve")).toEqual([{ helper: server.row.helper_id, round: 1 }]);
    expect(server.pinNames()).toHaveLength(1);
  });

  it.each(["new", "allowed"])(
    "keeps the words that are being compared, whatever the server says meanwhile, of one that is %s",
    async (state) => {
      const server = keyServer("token");
      server.helper.state = state;
      await states(server, false);
      if (state === "allowed") await press("Compare");
      // Another computer in its place, with a signature and words of its own.
      const other = new KeyStub(() => server.row.asked).computer({ machine: server.row.machine, state }, new Uint8Array(32).fill(7));
      server.state.helpers = [other];
      await app.to("background");
      await app.to("active");
      expect(server.sent.filter((s) => s.name === "key-helpers").length).toBeGreaterThan(1);
      expect(screen.getByLabelText("1, split")).toBeTruthy();
      await press(/^They match/);
      // What was compared is what is kept and allowed; the one in its place is not.
      expect(server.bodies("key-helper-approve")).toEqual([{ helper: server.row.helper_id, round: 1 }]);
    },
  );

  it("keeps them also while the computer is gone or can't be checked for a moment", async () => {
    const server = keyServer("token");
    server.helper.state = "new";
    await states(server, false);
    const other = new KeyStub(() => server.row.asked).computer({ machine: server.row.machine, state: "new" }, new Uint8Array(32).fill(7));
    for (const helpers of [[{ ...server.helper, sig: "" }], [], [other]]) {
      server.state.helpers = helpers;
      await app.to("background");
      await app.to("active");
      expect(screen.getByLabelText("1, split")).toBeTruthy();
    }
    await press(/^They match/);
    expect(server.bodies("key-helper-approve")).toEqual([{ helper: server.row.helper_id, round: 1 }]);
  });

  it("an allowed one that wasn't compared here says so, and says what a mismatch does before it is pressed", async () => {
    const server = keyServer("token");
    await open(server, {}, false);
    await tab("Computers");
    await fireEvent.press(await screen.findByRole("button", { name: "“Studio”, Allowed · Not compared here" }));
    await press("Compare");
    expect(screen.getByText(/If they don’t match, “Studio” can’t ask any more/)).toBeTruthy();
    await press("They don’t match");
    await screen.findByText(/The words didn’t match/);
    expect(server.bodies("key-helper-nomatch")).toHaveLength(1);
    expect(server.pinNames()).toEqual([]);
  });

  it("words that differ block it, and it can be compared again or removed", async () => {
    const server = keyServer("token");
    server.helper.state = "nomatch";
    await states(server, false);
    await press("Compare again");
    await press("They match, allow");
    await screen.findByText("Allowed computer");
    expect(server.bodies("key-helper-approve")).toEqual([{ helper: server.row.helper_id, round: 1, unblock: true }]);
  });

  it("Block and Allow again keep what was compared; Remove asks first and forgets it", async () => {
    const server = keyServer("token");
    await states(server);
    expect(screen.getByText(/Both end its requests/)).toBeTruthy();
    await press("Block");
    await screen.findByText("Blocked computer");
    expect(server.pinNames()).toHaveLength(1);
    await press("Allow again");
    await screen.findByText("Allowed computer");
    await press("Remove");
    expect(screen.getByText("Remove this computer?")).toBeTruthy();
    expect(server.bodies("key-helper-remove")).toEqual([]);
    await press("Keep");
    await press("Remove");
    await press("Remove");
    await screen.findByText(/No computer yet/);
    expect(server.bodies("key-helper-remove")).toHaveLength(1);
    expect(server.pinNames()).toEqual([]);
  });

  it("one that can't be checked has no words and no way to be allowed", async () => {
    const server = keyServer("token");
    server.helper.sig = server.helper.sig.replace(/^../, "AA");
    server.helper.state = "new";
    await states(server, false);
    expect(screen.queryByTestId("eight-words")).toBeNull();
    expect(screen.getAllByRole("button").map((b) => b.props.accessibilityLabel as string)).toEqual(["Back to Computers", "Remove"]);
  });

  it("one that isn't there any more says so, above those that are", async () => {
    await open(keyServer("token"), { machine: "another" });
    await screen.findByText("This computer isn’t there any more.");
    await press("Back to Computers");
    // At the first list Back leaves for wherever it was opened from.
    expect(screen.getByRole("button", { name: "Back" })).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: /^“Studio”/ }));
    await press("Back to Computers");
    expect(screen.getByRole("button", { name: /^“Studio”/ })).toBeTruthy();
  });

  it("without any it says what to run", async () => {
    const server = keyServer("token");
    server.state.helpers = [];
    await open(server);
    await tab("Computers");
    expect(await screen.findByLabelText("cadenza key pair")).toBeTruthy();
  });
});

describe("the list of open apps", () => {
  it("Android covers the page as soon as its window loses the focus, iOS as it becomes inactive", async () => {
    await open(keyServer("token"));
    await app.blur();
    expect(!!screen.queryByTestId("key-cover")).toBe(Platform.OS === "android");
    await app.focus();
    expect(screen.queryByTestId("key-cover")).toBeNull();
    await app.to("inactive");
    expect(screen.getByTestId("key-cover")).toBeTruthy();
    await app.to("active");
    expect(screen.queryByTestId("key-cover")).toBeNull();
  });

  it("on Android too", async () => {
    const os = Platform.OS;
    Object.assign(Platform, { OS: "android" });
    await open(keyServer("token"));
    await app.blur();
    expect(screen.getByTestId("key-cover")).toBeTruthy();
    // A focus that is never told must not leave the page covered.
    await app.to("active");
    expect(screen.queryByTestId("key-cover")).toBeNull();
    Object.assign(Platform, { OS: os });
  });

  it("nothing is read while the app is away", async () => {
    jest.useFakeTimers({ doNotFake: ["Date"] });
    const server = keyServer("token");
    await open(server);
    const first = server.sent.length;
    await act(() => jest.advanceTimersByTimeAsync(60_000));
    expect(server.sent.length).toBeGreaterThan(first);
    await app.to("background");
    const before = server.sent.length;
    await act(() => jest.advanceTimersByTimeAsync(60_000));
    expect(server.sent.length).toBe(before);
    jest.useRealTimers();
    await app.to("active");
    await waitFor(() => expect(server.sent.length).toBeGreaterThan(before));
  });
});

describe("in the library", () => {
  // What is remembered of a source outlives the library, so each test has a source of its own.
  let sources = 0;
  async function library(server: Server, signedIn = true, id = `source-${++sources}`) {
    jest.spyOn(Date, "now").mockReturnValue(server.row.asked * 1000);
    await server.compare();
    const source = { ...aSource(KEY_SERVER, "Work"), id };
    const { Wrapper, shell } = shellOf([source], { signedIn: signedIn ? [source.id] : [], client: server.client });
    await render(
      <Wrapper>
        <KeysInLibrary />
      </Wrapper>,
    );
    await act(async () => undefined);
    return { shell, source };
  }

  it("the keys in use stand in a group of their own, open their page, and can be stopped there", async () => {
    const server = keyServer("token");
    Object.assign(server.row, { state: "live", given: server.row.asked, duration: 900, until: server.row.asked + 900 });
    const { shell, source } = await library(server);
    expect(await screen.findByRole("header", { name: "Keys in use" })).toBeTruthy();
    await press(/^TOKEN/);
    const screenOf = { name: "agent-keys", source: source.id, client: server.client, request: server.row.id };
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: screenOf });
    await press("Stop uses of TOKEN");
    await waitFor(() => expect(screen.queryByTestId("library-keys")).toBeNull());
  });

  it("keeps Stop in the group until the next read confirms the end", async () => {
    await endingRow(library, 30_000);
  });

  describe("keeps the rows below where they are", () => {
    const use = (server: Server) =>
      Object.assign(server.row, { state: "live", given: server.row.asked, duration: 900, until: server.row.asked + 900 });
    const room = (id: string) =>
      StyleSheet.flatten(screen.getByTestId(id).props.style as object) as { height?: number; minHeight?: number };
    const laidOut = (height: number) =>
      fireEvent(screen.getByTestId("library-keys-group"), "layout", { nativeEvent: { layout: { height } } });

    it("with the room the group had last time, before anything was answered", async () => {
      const first = keyServer("token");
      use(first);
      const { source } = await library(first);
      await screen.findByTestId("library-keys-group");
      await laidOut(150.4);
      const kept = [...noteMocks.flags].filter(([key]) => key.includes("keys-room"));
      expect(kept).toEqual([[`cadenza.library.keys-room.${source.id}`, "151"]]);
      await screen.unmount();
      const second = keyServer("token");
      use(second);
      second.state.fails["key-requests"] = new ApiError("internal", "The server is busy.", 503);
      await library(second, true, source.id);
      expect(room("keys-room").height).toBe(151);
      await screen.unmount();
      await library(first, true, source.id);
      await screen.findByTestId("library-keys-group");
      expect(room("library-keys").minHeight).toBe(151);
    });

    it("while the source didn't say yet whether it offers keys", async () => {
      const server = keyServer("token");
      const client = { ...server.client, call: jest.fn(() => new Promise(() => undefined)) } as unknown as Server["client"];
      noteMocks.flags.set("cadenza.library.keys-room.quiet", "150");
      await library({ ...server, client }, true, "quiet");
      expect(room("keys-room").height).toBe(150);
    });

    it("when the last key is over: the room stays until the library is left", async () => {
      const server = keyServer("token");
      use(server);
      const { source } = await library(server);
      await screen.findByTestId("library-keys-group");
      await laidOut(150);
      await press("Stop uses of TOKEN");
      await screen.findByText("No key is in use.");
      expect(room("library-keys").minHeight).toBe(150);
      await laidOut(60);
      expect(room("library-keys").minHeight).toBe(150);
      expect([...noteMocks.flags.keys()].filter((key) => key.includes("keys-room"))).toEqual([]);
      await screen.unmount();
      await library(server, true, source.id);
      expect([screen.queryByTestId("library-keys"), screen.queryByTestId("keys-room")]).toEqual([null, null]);
    });

    it("but not where the source doesn't offer keys any more", async () => {
      const server = keyServer("token");
      use(server);
      const { source } = await library(server);
      await screen.findByTestId("library-keys-group");
      await laidOut(150);
      await act(async () => heardFeatures(server.client, ["share"]));
      expect([screen.queryByTestId("library-keys"), screen.queryByTestId("keys-room")]).toEqual([null, null]);
      await waitFor(() => expect(noteMocks.flags.has(`cadenza.library.keys-room.${source.id}`)).toBe(false));
    });
  });

  it("a command that still runs after Stop stays, without Stop", async () => {
    const server = keyServer("token");
    const at = server.row.asked;
    Object.assign(server.row, { state: "closed", result: "stopped", given: at, duration: 900, closed: at, confirmed: 1 });
    server.row.runs = [aRun({ at, result: "running", argv: ["make"] })];
    await library(server);
    expect(await screen.findByText("Stopped · Still running")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Stop/ })).toBeNull();
  });

  it("nothing shows and nothing is asked while no key is in use, or where the source doesn't offer keys", async () => {
    const server = keyServer("token");
    await library(server);
    expect(screen.queryByTestId("library-keys")).toBeNull();
    const off = keyServer("token");
    heardFeatures(off.client, ["share"]);
    await library(off);
    expect(off.sent).toEqual([]);
    expect(screen.queryByTestId("library-keys")).toBeNull();
  });

  it("a source its person signed out of is asked for nothing", async () => {
    const server = keyServer("token");
    Object.assign(server.row, { state: "live", given: server.row.asked, duration: 900, until: server.row.asked + 900 });
    await library(server, false);
    expect(server.sent).toEqual([]);
    expect(screen.queryByTestId("library-keys")).toBeNull();
  });
});
