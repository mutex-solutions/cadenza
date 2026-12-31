// Closed drawings whose last save got no answer: the server may have them, and then the library would show one twice. Each
// save goes out once more as it was, after pauses that grow while there is still no answer.
import { useEffect } from "react";
import { retryDelay } from "@cadenza/app-state";
import { mayTry } from "@cadenza/app-state/web";
import { useServices } from "../../app/services.tsx";
import { quietly } from "../../app/staleChunks.ts";
import { words } from "../../app/unsentStore.ts";
import { HOME } from "../../app/unsentWords.ts";
import { onKeptDrawings } from "../artifact/drawing/keptInNote.ts";
import type { Draft } from "../artifact/drawing/unsavedDrawings.ts";

/** Not those in a note, which are kept under the note and offered beside their place there. */
function unanswered(source: string): string[] {
  return words.all(source, "drawing").flatMap(([name, text]) => {
    if (name.includes("/") && !name.startsWith("copy/")) return [];
    try {
      return (JSON.parse(text) as Draft).sent ? [name] : [];
    } catch {
      return []; // not ours to read
    }
  });
}

export function useUnansweredDrawings(): void {
  const app = useServices();
  useEffect(() => {
    let stopped = false;
    let running = false;
    let tries = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const ask = async () => {
      clearTimeout(timer);
      timer = undefined;
      const names = unanswered(app.source?.id ?? HOME);
      if (stopped || running || !names.length || !mayTry(navigator.onLine, false, app.client.baseUrl, location.href)) return;
      running = true;
      let why: unknown;
      try {
        const { settleKept } = await quietly(() => import("../artifact/drawing/putKept.ts"));
        for (const name of names) {
          const failed = stopped || (await settleKept(app, name));
          if (failed) why = failed;
          else tries = 0;
        }
      } catch (e) {
        why = e;
      }
      running = false;
      if (why && !stopped) timer = setTimeout(() => void ask(), retryDelay(tries++, why));
    };
    const look = () => {
      if (timer === undefined) void ask();
    };
    const now = () => void ask();
    now();
    const off = onKeptDrawings(look);
    window.addEventListener("online", now);
    return () => {
      stopped = true;
      clearTimeout(timer);
      off();
      window.removeEventListener("online", now);
    };
  }, [app]);
}
