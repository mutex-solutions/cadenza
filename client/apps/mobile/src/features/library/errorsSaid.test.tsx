// What a screen reader says by itself when the library goes wrong: each new error once, on both phones.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AccessibilityInfo, Platform } from "react-native";
import type { SourcesLibraryState } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions");
const items = [libItem("a1", { title: "Checkout" })];
const home = (reachable = true, rows = items) => ({ libs: [sourceLib("home", rows, { reachable })] });

async function open(state: Partial<SourcesLibraryState>, conns: Record<string, unknown> = {}) {
  const library = fakeLibrary(state);
  const { Wrapper } = shellWith(library, undefined, conns);
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  const emit = (next: Partial<SourcesLibraryState>) => act(async () => library.emit(next));
  const pull = async (end: Partial<SourcesLibraryState>) => {
    await emit({ refreshing: true, error: null });
    await emit(end);
    await emit({ refreshing: false });
  };
  return { emit, pull };
}

type Phone = "ios" | "android";

function on(os: Phone) {
  beforeEach(() => {
    jest.replaceProperty(Platform, "OS", os);
    say.mockClear();
  });
  afterEach(() => void jest.restoreAllMocks());

  /**
   * How often words with this in them are said: by request, and on Android by each live region that shows them, as its
   * words are new there.
   */
  return (words: RegExp) =>
    say.mock.calls.filter(([text]) => words.test(text)).length +
    (os === "ios" ? 0 : screen.queryAllByText(words).filter((line) => live(line)).length);
}

function live(line: ReturnType<typeof screen.getByText>): boolean {
  for (let at: typeof line | null = line; at; at = at.parent) if (at.props.accessibilityLiveRegion === "polite") return true;
  return false;
}

const PHONES: Phone[] = ["ios", "android"];

describe.each(PHONES)("an error on %s", (os) => {
  const times = on(os);

  it("an error is said once, and once more when another pull ends with it", async () => {
    const { emit, pull } = await open(home());
    await emit({ error: "Not now." });
    expect(times(/Not now/)).toBe(1);
    await emit({ libs: home().libs });
    expect(times(/Not now/)).toBe(1);
    say.mockClear();
    await pull({ error: "Not now." });
    expect(screen.getAllByText("Not now.")).toHaveLength(2);
    expect(times(/Not now/)).toBe(1);
  });

  it("an error that a lost connection hid for a while isn't said again", async () => {
    const { emit } = await open(home());
    await emit({ error: "Not now." });
    await emit(home(false));
    expect(screen.queryByText("Not now.")).toBeNull();
    await emit(home());
    expect(screen.getByText("Not now.")).toBeTruthy();
    expect(times(/Not now/)).toBe(1);
  });

  it("an error of what was shared with you is said once, also after a search", async () => {
    const refuse = () => Promise.reject(new ApiError("conflict", "Shares are off", 409));
    const { client } = fakeClient({ shared: refuse, drafts: { drafts: [] } });
    await open(home(), { home: { signedIn: true, client } });
    await screen.findByText("Shares are off.");
    const search = screen.getByTestId("search");
    await fireEvent.changeText(search, "check");
    expect(screen.queryByText("Shares are off.")).toBeNull();
    await fireEvent.changeText(search, "");
    expect(screen.getByText("Shares are off.")).toBeTruthy();
    expect(times(/Shares are off/)).toBe(1);
  });
});

describe.each(PHONES)("a server that is away on %s", (os) => {
  const times = on(os);

  it("a server that is away is said once, over the rows and in place of them", async () => {
    const rows = await open(home());
    await rows.pull(home(false));
    expect(times(/Can't reach home/)).toBe(1);
    await screen.unmount();
    say.mockClear();
    const empty = await open(home(true, []));
    await empty.pull(home(false, []));
    expect(screen.getAllByText("Can't reach home.")).toHaveLength(2);
    expect(times(/Can't reach home/)).toBe(1);
  });

  it("a server known to be away is said once when the line that said so gives way to the empty page, and back", async () => {
    const { client } = fakeClient({ drafts: { drafts: [] } });
    const conns = { home: { signedIn: true, client, sync: { getState: () => ({ connection: "offline" }) } } };
    const { pull } = await open(home(true, []), conns);
    expect(screen.getByTestId("offline-line")).toBeTruthy();
    say.mockClear();
    await pull(home(false, []));
    expect(screen.queryByTestId("offline-line")).toBeNull();
    expect(screen.getAllByText("Can't reach home.")).toHaveLength(2);
    expect(times(/Can't reach home/)).toBe(1);
    say.mockClear();
    await pull(home(false));
    expect(screen.getByTestId("offline-line")).toBeTruthy();
    expect(times(/Can't reach home/)).toBe(1);
  });

  it("a pull that ends as before still says how it ended", async () => {
    const { pull } = await open(home(false));
    expect(times(/Can't reach home/)).toBe(1);
    say.mockClear();
    await pull({});
    expect(times(/Can't reach home/)).toBe(1);
  });
});
