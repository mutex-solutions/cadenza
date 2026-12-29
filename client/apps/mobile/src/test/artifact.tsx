// Fakes for the artifact, link, upload and reply component tests: a client
// whose `call` is a jest.fn answering from a table, a shell with a jest.fn
// toast, a sync engine holding fixed thread views, and builders for the
// server's shapes. Nothing here touches the network.
import { afterEach, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { render } from "@testing-library/react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import type { ApiError, Client, SyncEngine, SyncState } from "@cadenza/app-transport";
import type { AccessRequest, QuestionView, ReplyView, Session, ThreadSummary, ThreadView } from "@cadenza/app-transport/api";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { ShellContext, type Shell } from "../app/shell";
import { AppContext, type AppContextValue } from "../context";
import { unsent } from "../lib/unsent";

// What one test wrote and didn't send isn't there in the next.
afterEach(() => unsent.forget("src1"));

type Handler = (opts: unknown) => unknown;
export type CallMock = jest.Mock<(name: string, opts?: unknown) => Promise<unknown>>;

/** What every server says of itself; this one is from before artifacts could be shared themselves. */
const version = () => ({ server: "0.3.9", features: [] });

/** A Client whose call answers from handlers (by endpoint name); unknown names reject. */
export function fakeClient(handlers: Record<string, Handler> = {}): Client & { call: CallMock } {
  const call: CallMock = jest.fn(async (name: string, opts?: unknown) => {
    const h = handlers[name] ?? (name === "version" ? version : undefined);
    if (!h) throw new Error(`unexpected call ${name}`);
    return h(opts);
  });
  return { call, baseUrl: "https://cadenza.test", authHeaders: () => ({}) } as unknown as Client & { call: CallMock };
}

/** A sync engine that only holds the given thread views. */
export function fakeSync(threads: Record<string, ThreadView> = {}, unavailable: Record<string, ApiError> = {}) {
  const state = { ready: true, fromCache: false, inbox: [], threads, unavailable, cursor: 0, connection: "live" } as unknown as SyncState;
  return {
    subscribe: () => () => undefined,
    onChange: jest.fn<SyncEngine["onChange"]>(() => () => undefined),
    getState: () => state,
    openThread: jest.fn<(id: string) => Promise<void>>(async () => undefined),
    refreshThread: jest.fn<(id: string) => Promise<void>>(async () => undefined),
    scheduleThread: jest.fn<(id: string) => void>(),
    markRead: jest.fn<(id: string) => Promise<void>>(async () => undefined),
  };
}

type FakeSync = ReturnType<typeof fakeSync>;

/** An empty merged library, one object so useSyncExternalStore sees it unchanged. */
const NO_LIBS = { libs: [], filter: EMPTY_FILTER };

export function fakeShell(over: Partial<Shell> = {}): Shell & { toast: jest.Mock<Shell["toast"]> } {
  return {
    sources: {
      list: [],
      conns: {},
      library: {
        star: jest.fn(async () => "taken"),
        markSeen: jest.fn(),
        removed: jest.fn(),
        returned: jest.fn(),
        subscribe: () => () => undefined,
        getState: () => NO_LIBS,
      },
    } as unknown as Shell["sources"],
    store: {} as Shell["store"],
    nav: jest.fn(),
    appearance: "light",
    setAppearance: jest.fn(),
    toast: jest.fn<Shell["toast"]>(),
    news: jest.fn<Shell["news"]>(),
    ...over,
  } as Shell & { toast: jest.Mock<Shell["toast"]> };
}

const METRICS = { frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 0, left: 0, right: 0, bottom: 0 } };

interface AppParts {
  client?: Client;
  sync?: FakeSync;
  shell?: Shell;
  files?: Partial<AppContextValue["files"]>;
  viewerJs?: string;
  /** Hears of each draft that is none any more. */
  draftGone?: (id: string) => Promise<void>;
}

/** ui inside a shell and one source (client, sync, files), to render or to render again. */
export function inApp(ui: ReactElement, opts: AppParts = {}): ReactElement {
  const shell = opts.shell ?? fakeShell();
  const app: AppContextValue = {
    sourceId: "src1",
    client: opts.client ?? fakeClient(),
    sync: (opts.sync ?? fakeSync()) as unknown as SyncEngine,
    serverUrl: "https://cadenza.test",
    files: {
      get: jest.fn(async () => "https://files.test/x"),
      keep: jest.fn(async () => undefined),
      copy: jest.fn(async () => undefined),
      text: jest.fn(async () => undefined),
      notKept: jest.fn(async () => []),
      picture: jest.fn(async () => undefined),
      ...opts.files,
    },
    viewer: { get: async () => opts.viewerJs, part: async () => undefined },
    drafts: { gone: opts.draftGone ?? (async () => undefined) },
    devices: {
      get: async () => null,
      set: async () => undefined,
      clear: async () => undefined,
      forget: async () => undefined,
      wanted: async () => false,
      paused: async () => false,
      pause: async () => undefined,
      still: () => true,
      queue: {},
    },
    nav: jest.fn(),
  };
  return (
    <SafeAreaProvider initialMetrics={METRICS}>
      <ShellContext.Provider value={shell}>
        <AppContext.Provider value={app}>{ui}</AppContext.Provider>
      </ShellContext.Provider>
    </SafeAreaProvider>
  );
}

/** Renders ui as inApp gives it. */
export async function renderInApp(ui: ReactElement, opts: AppParts = {}) {
  return render(inApp(ui, opts));
}

/** Asked for each: a file that runs for over a minute on a busy machine still makes something of "just now". */
const now = () => Date.now();

export function aThread(over: Partial<ThreadSummary> = {}): ThreadSummary {
  return {
    id: "t1",
    title: "Login redesign",
    status: "active",
    machine: "laptop",
    agent: "claude-code",
    posts: 1,
    open_questions: 0,
    updated_at: now(),
    kind: "agent",
    ...over,
  };
}

export function aQuestion(over: Partial<QuestionView> = {}): QuestionView {
  return {
    id: "q1",
    text_html: "<p>Which colour?</p>",
    choices: ["Red", "Blue"],
    waiting: true,
    status: "open",
    created_at: now(),
    ...over,
  };
}

export function aReply(over: Partial<ReplyView> = {}): ReplyView {
  return { id: "r1", kind: "note", thread: "t1", post: "p1", text: "Looks good", delivered: false, created_at: now(), ...over };
}

export function aView(over: Partial<ThreadView> = {}): ThreadView {
  return {
    thread: aThread(),
    posts: [{ id: "p1", seq: 1, title: "First draft", summary_html: "<p>The first cut</p>", attachments: [], created_at: now() }],
    questions: [],
    replies: [],
    ...over,
  };
}

export function anAccessRequest(over: Partial<AccessRequest> = {}): AccessRequest {
  return {
    id: "ar1",
    artifact_id: "t1",
    session_id: "s1",
    machine_id: "m1",
    reason: "I need the spec to write tests",
    wants: "read",
    status: "open",
    created_at: now(),
    expires_at: now() + 3_600_000,
    ...over,
  };
}

export function aSession(over: Partial<Session> = {}): Session {
  return {
    id: "s1abcdef",
    machine_id: "m1",
    machine: "laptop",
    agent: "claude-code",
    repo: "cadenza",
    created_at: now(),
    last_used_at: now(),
    ...over,
  };
}
