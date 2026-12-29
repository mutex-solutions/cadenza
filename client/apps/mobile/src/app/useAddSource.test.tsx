import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import type { NavAction, Screen } from "../lib/nav";
import type { SourceToken } from "../lib/sourceStore";
import { networkThatSendsOn } from "../test/sendsOn";
import { NAME_WAIT_MS } from "./nameToAsk";
import { ShellContext, type Shell } from "./shell";
import { NO_ALSO } from "./useAlso";
import { useAddSource } from "./useAddSource";

const mockAnswers: Record<string, unknown> = {};
const mockCall = jest.fn(async (name: string, _opts?: unknown) => {
  const a = await mockAnswers[name];
  if (a instanceof Error) throw a;
  return a;
});
/** What each client was made with. */
const mockMade: { fetch?: typeof fetch }[] = [];
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<object>("@cadenza/app-transport"),
  createClient: (o: { fetch?: typeof fetch }) => (mockMade.push(o), { call: mockCall }),
}));

jest.mock("../native/secureStore", () => {
  let seen: string | null = null;
  return { secureStore: { getItemAsync: async () => seen, setItemAsync: async (_key: string, value: string) => void (seen = value) } };
});

const URL_ = "https://cz.test";
const TOKEN: SourceToken = { kind: "password", token: "t" };
const NEW: PeopleSettings = {
  handle: "",
  name: "Mai Tran",
  who_can_send: "approve",
  contacts: [],
  blocked: [],
  sent_to: [],
  people_field: "everybody",
  suggested: "mai.tran",
  suggested_from: "email",
  ask_handle: true,
};

/** Signs in from a screen, and gives what the app was told to show, in order. */
async function signIn(
  top: Screen,
  add: (...a: unknown[]) => Promise<object> = async () => ({ id: "cz.test", name: "Work", url: URL_ }),
  given?: string,
) {
  const nav = jest.fn<(a: NavAction) => void>();
  const toast = jest.fn();
  const ref: { current?: ReturnType<typeof useAddSource> } = {};
  function Probe() {
    ref.current = useAddSource(top);
    return null;
  }
  const here = { signedIn: true, as: TOKEN };
  const shell = (conns = {}) => {
    const library = { getState: () => ({ allLibs: [] }) };
    const list = [{ id: "cz.test", name: "Work", url: URL_ }];
    return {
      nav,
      toast,
      sources: { add, isSignedIn: (_: string, as = here.as) => here.signedIn && as === here.as, conns, list, library, modes: {} },
    } as unknown as Shell;
  };
  const ui = (value: Shell) => (
    <ShellContext.Provider value={value}>
      <Probe />
    </ShellContext.Provider>
  );
  const { rerender } = await render(ui(shell()));
  const done = ref.current!(URL_, TOKEN, NO_ALSO, given);
  done.catch(() => undefined);
  await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
  /** The new source has its connection. */
  const connected = async () => {
    const client = { call: async () => ({ features: ["share"] }) };
    await rerender(ui(shell({ "cz.test": { signedIn: true, client, source: { id: "cz.test", url: URL_ } } })));
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
  };
  return { nav, toast, done, here, connected, shown: () => nav.mock.calls.map(([a]) => a) };
}

const library = { type: "reset", screen: { name: "library" } };
const nameScreen = (owner = false) => ({ type: "offer", screen: { name: "your-name", source: "cz.test", people: NEW, owner } });

describe("useAddSource", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    for (const k of Object.keys(mockAnswers)) delete mockAnswers[k];
    Object.assign(mockAnswers, { people: NEW, me: { role: "member" }, "people-set": NEW });
    mockCall.mockClear();
  });
  afterEach(() => void jest.useRealTimers());

  it("offers longer recovery codes once after signing in, not on every sign-in", async () => {
    mockAnswers.me = { owner_id: "short", mode: "public" };
    mockAnswers.people = { ...NEW, ask_handle: false };
    mockAnswers.passkeys = { old_recovery_codes: true };
    const first = await signIn({ name: "library" });
    expect(first.toast).toHaveBeenCalledWith(expect.stringContaining("shorter recovery codes"), undefined, 0);
    const again = await signIn({ name: "library" });
    expect(again.toast).toHaveBeenCalledTimes(1);
    expect(again.toast).toHaveBeenCalledWith("Signed in to Work");
  });

  it("says which address the person gave, so that a source they have from there moves along", async () => {
    const add = jest.fn(async (..._a: unknown[]) => ({ id: "cz.test", name: "Work", url: URL_ }));
    await signIn({ name: "library" }, add, "https://old.test");
    expect(add).toHaveBeenCalledWith(URL_, TOKEN, "https://old.test");
  });

  it("asks beside the sign-in at the source only", async () => {
    await signIn({ name: "library" });
    jest.useRealTimers();
    const went = networkThatSendsOn();
    const send = mockMade.at(-1)?.fetch ?? globalThis.fetch;
    await expect(send(`${URL_}/api/v1/people`, { headers: { Authorization: "Bearer t" } })).rejects.toThrow();
    expect(went).toEqual([]);
    jest.restoreAllMocks();
  });

  it("shows a new account its name, over the library, after the first sign-in", async () => {
    const s = await signIn({ name: "library" });
    expect(s.shown()).toEqual([library, nameScreen()]);
    expect(s.toast).toHaveBeenCalledWith("Signed in to Work");
  });

  it("goes back to where a source was added from first, so that Back never leads to the code", async () => {
    expect((await signIn({ name: "add-source" })).shown()).toEqual([{ type: "pop" }, nameScreen()]);
    expect((await signIn({ name: "welcome" })).shown()).toEqual([{ type: "pop" }, nameScreen()]);
  });

  it("knows the owner of the server, and shows the screen also when it can't tell", async () => {
    mockAnswers.me = { role: "owner" };
    expect((await signIn({ name: "library" })).shown()).toEqual([library, nameScreen(true)]);
    mockAnswers.me = new Error("no");
    expect((await signIn({ name: "library" })).shown()).toEqual([library, nameScreen()]);
  });

  it("shows nothing to somebody on the way to what a link names, and tells the server so", async () => {
    const s = await signIn({ name: "add-source", url: URL_, toOpen: true });
    expect(s.shown()).toEqual([{ type: "pop" }]);
    expect(mockCall).toHaveBeenCalledWith("people-set", { body: { handle_seen: true } });
  });

  it.each([
    [
      "a link to somebody's artifact, as an offer",
      "/l/tok_12345",
      {
        type: "push",
        screen: { name: "share-door", source: "cz.test", origin: URL_, token: "tok_12345" },
      },
    ],
    ["an artifact", "/a/abcd1234", { type: "open", source: "cz.test", id: "abcd1234", at: undefined }],
  ])("opens the link that asked for the sign-in once: %s", async (_, path, want) => {
    const s = await signIn({ name: "add-source", url: URL_, toOpen: true, link: URL_ + path });
    expect(s.shown()).toEqual([{ type: "pop" }]);
    await s.connected();
    await s.connected();
    expect(s.shown()).toEqual([{ type: "pop" }, want]);
    expect(mockCall).not.toHaveBeenCalledWith("share-link-accept", expect.anything());
  });

  it("opens no link of another server than the one signed in to", async () => {
    const s = await signIn({ name: "add-source", url: URL_, toOpen: true, link: "https://other.test/a/abcd1234" });
    await s.connected();
    expect(s.shown()).toEqual([{ type: "pop" }]);
  });

  it.each([
    ["a server before v0.3.8, or Local", { ...NEW, people_field: undefined, suggested: undefined, ask_handle: undefined }],
    ["a server that names nobody but says to ask", { ...NEW, people_field: undefined }],
    ["an account from before", { ...NEW, ask_handle: false }],
    ["a name that is live", { ...NEW, handle: "mai", suggested: undefined }],
    ["no connection", new ApiError("offline", "no answer", 0)],
    ["an error of the server", new ApiError("internal", "broken", 500)],
  ])("shows nothing with %s, and the person is signed in", async (_, people) => {
    mockAnswers.people = people;
    const s = await signIn({ name: "library" });
    await expect(s.done).resolves.toBeUndefined();
    expect(s.shown()).toEqual([library]);
    expect(mockCall).not.toHaveBeenCalledWith("people-set", expect.anything());
  });

  it("doesn't hold the sign-in up for the answer, and one that comes late shows nothing", async () => {
    let answer = (_: unknown) => {};
    mockAnswers.people = new Promise((r) => (answer = r));
    const s = await signIn({ name: "library" });
    await expect(s.done).resolves.toBeUndefined();
    expect(s.shown()).toEqual([library]);
    await act(async () => void (await jest.advanceTimersByTimeAsync(NAME_WAIT_MS)));
    answer(NEW);
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(s.shown()).toEqual([library]);
  });

  it("shows nothing for a source that was signed out or removed before the answer", async () => {
    let answer = (_: unknown) => {};
    mockAnswers.people = new Promise((r) => (answer = r));
    const s = await signIn({ name: "library" });
    s.here.signedIn = false;
    answer(NEW);
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(s.shown()).toEqual([library]);
  });

  it("shows nothing of one account to another that signed in to the source before the answer", async () => {
    let answer = (_: unknown) => {};
    mockAnswers.people = new Promise((r) => (answer = r));
    let codes = (_: unknown) => {};
    mockAnswers.passkeys = new Promise((r) => (codes = r));
    mockAnswers.me = { owner_id: "ana", role: "member" };
    const s = await signIn({ name: "library" });
    s.here.as = { kind: "password", token: "ben" };
    answer(NEW);
    codes({ old_recovery_codes: true });
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(s.shown()).toEqual([library]);
    expect(s.toast.mock.calls).toEqual([["Signed in to Work"]]);
  });

  it("shows nothing when the sign-in could not be kept", async () => {
    const s = await signIn({ name: "add-source" }, () => Promise.reject(new Error("The phone is full")));
    await expect(s.done).rejects.toThrow("The phone is full");
    expect(s.shown()).toEqual([]);
  });
});
