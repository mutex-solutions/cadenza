// The question before a sign-out deletes words that were not sent from this browser. Nothing waits: no question.
import { PlainError } from "@cadenza/app-transport";
import { useState, type ReactNode } from "react";
import { countWaiting, leavingWords } from "@cadenza/app-state";
import { Confirm } from "@cadenza/ui-web";
import { allAnswers, writtenFor } from "../features/artifact/cards/answers.ts";
import { unsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { unsentNotes } from "./keptNotes.ts";
import { words } from "./unsentStore.ts";
import { bare, HOME } from "./unsentWords.ts";

type Doing = Parameters<typeof leavingWords.lost>[1];

/** What leaving one source deletes here, in words, or leaving this server, which deletes what waits for all of them. @internal */
export function lostHere(doing: Doing, source?: string): string {
  const drafts = unsavedDrafts();
  const all = [...new Set([source ?? HOME, ...words.sources(), ...writtenFor(), ...drafts.sources()])];
  // Also what waits for a server that was at the same address before.
  const sources = source ? all.filter((s) => bare(s) === source) : all;
  // Text of a canvas that saves itself counts like the text of a draft.
  const canvases = sources.reduce((n, s) => n + drafts.count(s) + unsentNotes(s).length, 0);
  const answers = sources.flatMap((s) => allAnswers(s).map(([key, w]) => [`${s}/${key}`, w] as const));
  const [drawings, forms] = (["drawing", "form"] as const).map((kind) => sources.reduce((n, s) => n + words.all(s, kind).length, 0));
  return leavingWords.lost({ ...countWaiting(answers, canvases), drawings, forms }, doing, "browser");
}

/**
 * What a question says will be lost. look counts it as the question opens; check counts again before anything is deleted,
 * and when another tab changed it, shows that and throws, so that the question (Confirm) stays.
 */
export function useLost(doing: Doing, source?: string) {
  const [lost, setLost] = useState("");
  const look = () => {
    const now = lostHere(doing, source);
    setLost(now);
    return now;
  };
  const check = () => {
    const now = look();
    if (now && now !== lost) throw new PlainError(leavingWords.changed);
  };
  return { lost, look, check };
}

/** ask signs out, or first shows question, which goes on the screen. Without a source it is about this server. */
export function useAskSignOut(
  signOut: () => unknown,
  { source, name }: { source?: string; name?: string } = {},
): { ask: () => void; question: ReactNode } {
  const { lost, look, check } = useLost("Signing out", source);
  const [asking, setAsking] = useState(false);
  const ask = () => {
    if (look()) setAsking(true);
    else void signOut();
  };
  const question = asking && (
    <Confirm
      title={name ? `Sign out of ${name}?` : "Sign out?"}
      confirmLabel={leavingWords.confirm}
      cancelLabel={leavingWords.stay}
      danger
      onConfirm={async () => {
        check();
        await signOut();
      }}
      onClose={() => setAsking(false)}
    >
      {lost}
    </Confirm>
  );
  return { ask, question };
}
