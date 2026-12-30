// "Test all devices": asks each source for a test and waits until it really reaches this phone.
import { sourceWords } from "@cadenza/app-state";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppState } from "react-native";
import { useShell } from "../../../app/shell";
import { testServer, type TestResult } from "../../../lib/notifyTest";
import { relayServerOf } from "../../../lib/pushRegistration";
import { devicesOf } from "../../../lib/sourceStore";
import type { TestDone } from "../../../lib/recentNotifications";
import { onTestArrived, testsShown } from "../../../native/notifications";

export type TestState =
  | { is: "idle" }
  | { is: "sending" }
  | { is: "waiting"; seconds: number }
  | { is: "done"; results: { id: string; name: string; result: TestResult }[] };

const IDLE: TestState = { is: "idle" };

export function useTest() {
  const { sources, store } = useShell();
  const [state, setState] = useState<TestState>(IDLE);
  const [tests, setTests] = useState<TestDone[]>([]);
  const running = useRef(0);

  useEffect(() => {
    const run = running;
    void store.notificationTests().then(setTests, () => undefined);
    return () => void run.current++;
  }, [store]);

  const run = useCallback(
    async (ids: readonly string[]) => {
      const mine = ++running.current;
      const still = () => running.current === mine;
      setState({ is: "sending" });
      let away = false;
      const sub = AppState.addEventListener("change", (st) => {
        if (st !== "active") away = true;
      });
      let unsent = ids.length;
      let ticker: ReturnType<typeof setInterval> | undefined;
      const onSent = () => {
        if (--unsent || !still()) return;
        let seconds = 1;
        setState({ is: "waiting", seconds });
        ticker = setInterval(() => still() && setState({ is: "waiting", seconds: ++seconds }), 1000);
      };
      /** Tests that don't name their server wait for each other: two at once could not be told apart. */
      let unnamed: Promise<unknown> = Promise.resolve();
      const one = async (id: string) => {
        const conn = sources.conns[id];
        if (!conn) return null;
        const ids = devicesOf(store, id);
        const route = (await ids.get())?.route;
        const relayed = route === "relay" || route === undefined;
        const relayServer = relayed ? await relayServerOf(conn.client, ids).catch(() => undefined) : undefined;
        const send = () =>
          testServer({
            send: () => conn.client.call("notification-test"),
            relayServer,
            onArrived: onTestArrived,
            wasAway: () => away,
            shown: testsShown,
            onSent,
          });
        const before = unnamed;
        const result = relayServer ? send() : before.then(send);
        if (!relayServer) unnamed = result.catch(() => undefined);
        const at = Date.now();
        const said = await result;
        if (said?.is === "cant") onSent();
        return said && { id, name: sourceWords(sources.list, conn.source), result: said, at };
      };
      const results = (await Promise.all(ids.map((id) => one(id).catch(() => null)))).filter((r) => r !== null);
      sub.remove();
      clearInterval(ticker);
      if (results.length) {
        const done = results.map((r): TestDone => ({ source: r.id, name: r.name, at: r.at, is: r.result.is }));
        await store.addNotificationTests(done).catch(() => undefined);
        if (still()) setTests((was) => [...done, ...was]);
      }
      if (still()) setState(results.length ? { is: "done", results } : IDLE);
    },
    [sources, store],
  );
  const forget = useCallback(() => {
    running.current++;
    setState(IDLE);
  }, []);
  return { state, tests, run, forget };
}
