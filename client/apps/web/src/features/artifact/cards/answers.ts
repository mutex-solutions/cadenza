// Half-written answers and comments, one per question or version, kept in the tab they were written in until sent.
import { useCallback, useEffect, useSyncExternalStore } from "react";
import { unsentWords, type Unsent, type Words } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";

const PREFIX = "cadenza.answer.";
const listeners = new Set<() => void>();

/** The words kept under this key; empty when there are none. */
export function readAnswer(key: string): Record<string, string> {
  try {
    const raw: unknown = JSON.parse(sessionStorage.getItem(PREFIX + key) ?? "null");
    return Object.fromEntries(Object.entries(raw ?? {}).filter((e): e is [string, string] => typeof e[1] === "string"));
  } catch {
    return {};
  }
}

/** Keeps the words under this key; with none left the key goes. */
export function keepAnswer(key: string, answer: Words): void {
  try {
    if (!Object.values(answer).some(Boolean)) sessionStorage.removeItem(PREFIX + key);
    else sessionStorage.setItem(PREFIX + key, JSON.stringify(answer));
  } catch {
    /* storage blocked: nothing is kept */
  }
  for (const f of listeners) f();
}

export function subscribeAnswers(f: () => void): () => void {
  listeners.add(f);
  return () => void listeners.delete(f);
}

/** What was written for the version on screen and can't be sent any more. */
export function useUnsent(view: ThreadView, postId?: string): Unsent[] {
  const read = useCallback(() => unsentWords(view, readAnswer, postId), [view, postId]);
  const snapshot = useSyncExternalStore(subscribeAnswers, () => {
    const { unsent, arrived } = read();
    return `${unsent.map((u) => u.key).join()}:${arrived.join()}`;
  });
  useEffect(() => {
    for (const key of read().arrived) keepAnswer(key, {});
  }, [read, snapshot]);
  return read().unsent;
}

export function forgetAnswers(): void {
  try {
    for (const k of Object.keys(sessionStorage)) if (k.startsWith(PREFIX)) sessionStorage.removeItem(k);
  } catch {
    /* storage blocked: nothing is kept */
  }
}
