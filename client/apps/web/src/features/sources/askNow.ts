// A source has no live stream: it is asked for its changes every few seconds. When the browser is online again, that is
// too long to show it as there.
import { ApiError, steadyNow, type Client, type SyncEngine } from "@cadenza/app-transport";
import type { LibraryStore } from "@cadenza/app-state/web";
import { isAway } from "./sourceModel.ts";

/** A question sent this shortly before is the same question. An older one may be from before the network came back. */
const SAME_MOMENT_MS = 20;

/** The client to follow a source's changes with, and how to ask for them now. */
export function askNow(direct: Client, now: () => number) {
  let onItsWay: { at: number; answer: Promise<unknown> } | undefined;
  const call: Client["call"] = (name, ...args) => {
    const answer = direct.call(name, ...args);
    if (name === "events") {
      const sent = { at: now(), answer };
      const over = () => {
        if (onItsWay === sent) onItsWay = undefined;
      };
      onItsWay = sent;
      answer.then(over, over);
    }
    return answer;
  };

  let refusal: ApiError | undefined;
  let until = 0;
  let later: ReturnType<typeof setTimeout> | undefined;

  /** Count from the refusal, not from the browser's next online event. */
  function rows(error?: ApiError): void {
    if (error === refusal) return;
    clearTimeout(later);
    refusal = error;
    until = error?.rateLimited && error.retryAfter ? steadyNow() + error.retryAfter * 1000 : 0;
  }

  /** Online events and changes heard from the server share one retry. */
  function defer(reload: () => void): boolean {
    const left = until - steadyNow();
    clearTimeout(later);
    if (left <= 0) return false;
    later = setTimeout(
      () => {
        if (!defer(reload)) reload();
      },
      Math.min(left, 2_147_483_647),
    );
    return true;
  }

  /** One question: it takes the place of the next ordinary one. */
  function ask({ sync, library }: { sync: SyncEngine; library: LibraryStore }): void {
    // It answers there, but its rows did not come. When it was away altogether, they follow once it answers.
    if (library.getState().error && !isAway(sync.getState())) {
      const reload = () => void library.reload();
      if (!defer(reload)) reload();
      return;
    }
    if (!onItsWay || now() - onItsWay.at > SAME_MOMENT_MS) return sync.reconnect();
    onItsWay.answer.catch((e: unknown) => {
      if (e instanceof ApiError && e.offline) sync.reconnect();
    });
  }
  return { client: { ...direct, call }, ask, rows, defer };
}
