// A server that goes away while the library is open, and comes back: the screen on the app's own sources and connections.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { ShellContext, type Shell } from "../../app/shell";
import { useSources } from "../../app/useSources";
import type { SourceStore } from "../../lib/sourceStore";
import { NOW, session } from "../../test/calmLibrary";
import { fakeDisk } from "../../test/disk";
import { SafeArea } from "../../test/safeArea";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));
jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };

beforeEach(() => {
  jest.useFakeTimers({ now: NOW });
});
afterEach(() => {
  jest.restoreAllMocks();
  jest.useRealTimers();
});

/** The library with both servers; `gone` holds the addresses that don't answer, `asked` what went out. */
async function open() {
  const gone = new Set<string>();
  const asked: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (to) => {
    const url = new URL(String(to));
    asked.push(`${url.host} ${url.pathname.replace("/api/v1/", "")}`);
    if (gone.has(url.origin)) throw new TypeError("Network request failed");
    const items = session(url.host === "home.example" ? "home" : "work", 2);
    const answers: Record<string, object> = {
      "/api/v1/library": { items, counts: { total: 2, needs_you: 0, starred: 0, clients: [], agents: [], authors: [] } },
      "/api/v1/events": { events: [], last: 7 },
      "/api/v1/machines": { machines: [] },
      "/api/v1/threads": { threads: [] },
      "/api/v1/version": { mode: "local" },
      "/api/v1/drafts": { drafts: [] },
      "/api/v1/shared": { items: [] },
    };
    const answer = answers[url.pathname];
    return answer ? Response.json(answer) : Response.json({ error: { code: "not_found", message: "no" } }, { status: 404 });
  });
  const tokens = { [HOME.id]: { kind: "password", token: "h" }, [WORK.id]: { kind: "password", token: "w" } };
  const store = {
    load: async () => ({ sources: [HOME, WORK], tokens }),
    getDevice: async () => null,
    signInOf: () => 0,
  } as unknown as SourceStore;
  const disks = { [HOME.id]: fakeDisk(), [WORK.id]: fakeDisk() };
  const diskOf = (id: string) => disks[id]!;
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  function App() {
    const sources = useSources(store, diskOf);
    const shell = { nav: jest.fn(), toast: jest.fn(), sources } as unknown as Shell;
    return (
      <SafeArea>
        <ShellContext.Provider value={shell}>
          <LibraryScreen {...props} />
        </ShellContext.Provider>
      </SafeArea>
    );
  }
  await render(<App />);
  await pass(6000);
  return { gone, asked };
}

const pass = (ms: number) => act(async () => void (await jest.advanceTimersByTimeAsync(ms)));
const line = () => screen.queryByTestId("offline-line")?.props.children as string | undefined;
/** The list as drawn, headings and rows. */
const list = () => JSON.stringify(screen.getByTestId("library").props.data);

it("says by itself which server went away, moves nothing for it, and stops saying it once the server is back", async () => {
  const { gone } = await open();
  expect(line()).toBeUndefined();
  const before = list();
  gone.add(WORK.url);
  await pass(5000);
  expect(line()).toBe("Can't reach Work.");
  expect(list()).toBe(before);
  gone.add(HOME.url);
  await pass(5000);
  expect(line()).toBe("Can't reach some sources.");
  gone.delete(WORK.url);
  await pass(60_000);
  expect(line()).toBe("Can't reach Home.");
  gone.clear();
  await pass(72_000);
  expect(line()).toBeUndefined();
});

it("asks a server that is away less and less often, and only for changes", async () => {
  const { gone, asked } = await open();
  gone.add(WORK.url);
  asked.length = 0;
  await pass(300_000);
  const work = asked.filter((a) => a.startsWith("work.example"));
  expect(new Set(work)).toEqual(new Set(["work.example events"]));
  // After 5, 15, 35, 75 and then every 60 seconds, each up to a fifth later: a server that answers is asked 60 times.
  expect(work.length).toBeGreaterThanOrEqual(7);
  expect(work.length).toBeLessThanOrEqual(9);
});
