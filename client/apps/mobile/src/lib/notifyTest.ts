// "Arrived in 2 s" is said only when this phone itself got the test: what a server says about sending proves nothing.

/** How long a test may take before Settings says that none came. */
export const TEST_LIMIT_S = 10;

interface Content {
  title?: string | null;
  body?: string | null;
  data?: Record<string, unknown> | null;
}

/** Whether a notification is a server's test, and the relay's id of that server when it says one. */
export function arrivedTest({ title, body, data }: Content): { server?: string } | null {
  // The relay says the kind. A server's own Expo or Firebase project sends only the words.
  if (data?.kind !== undefined ? data.kind !== "test" : title !== "Cadenza" || !body?.startsWith("Test notification")) return null;
  return typeof data?.server === "string" && data.server ? { server: data.server } : {};
}

/** One server's test. arrived: after so many seconds. late: none came. cant: the server didn't send. */
export type TestResult = { is: "arrived"; seconds: number } | { is: "late" } | { is: "cant" };

export interface TestDeps {
  /** Asks one server to send its test; fails when it reached nobody. */
  send: () => Promise<unknown>;
  /** The relay's id of the server; undefined when its tests don't name it. */
  relayServer: string | undefined;
  /** Hears each test that reaches this phone. Returns the unsubscribe. */
  onArrived: (heard: (server: string | undefined) => void) => () => void;
  /** Whether the app was out of sight since: then a test may stand among the phone's notifications unheard. */
  wasAway: () => boolean;
  shown: () => Promise<{ server?: string; at: number }[]>;
  onSent: () => void;
  now?: () => number;
}

/** Sends one server's test and waits for it here; null when nobody can tell, as the app was away meanwhile. */
export async function testServer(d: TestDeps): Promise<TestResult | null> {
  const now = d.now ?? Date.now;
  const start = now();
  const after = (at: number): TestResult => ({ is: "arrived", seconds: Math.max(1, Math.round((at - start) / 1000)) });
  let timer: ReturnType<typeof setTimeout> | undefined;
  let heard: (r: TestResult) => void = () => undefined;
  const arrival = new Promise<TestResult>((resolve) => (heard = resolve));
  const stop = d.onArrived((server) => server === d.relayServer && heard(after(now())));
  try {
    const failed = await d.send().then(
      () => false,
      () => true,
    );
    if (failed) return await Promise.race([arrival, Promise.resolve<TestResult>({ is: "cant" })]);
    d.onSent();
    const none = new Promise<null>((resolve) => (timer = setTimeout(() => resolve(null), TEST_LIMIT_S * 1000)));
    const came = await Promise.race([arrival, none]);
    if (came || !d.wasAway()) return came ?? { is: "late" };
    const shown = (await d.shown().catch(() => [])).find((t) => t.server === d.relayServer && t.at >= start - 1000);
    return shown ? after(shown.at) : null;
  } finally {
    clearTimeout(timer);
    stop();
  }
}
