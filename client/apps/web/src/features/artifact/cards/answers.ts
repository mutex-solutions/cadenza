// Half-written answers and comments, one per question or version, kept in this browser until sent, for the source they
// were written in. They come back when the tab or the browser was closed. Nothing here sends them.
import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import {
  arrivedSpots,
  keepWhileSending,
  leftWords,
  onSpots,
  sameWords,
  settleSpots,
  unknownOwner,
  type Membership,
  type Unsent,
  type Words,
} from "@cadenza/app-state";
import type { Spot, ThreadView } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { dropOldAnswer, oldAnswer, words } from "../../../app/unsentStore.ts";
import { HOME, OLD_ANSWERS, oldAnswers, markOf, signInAt } from "../../../app/unsentWords.ts";

const listeners = new Set<() => void>();

/** The words this page wrote, under the mark they belong to. They come before storage, where another tab may have written since. */
const mine = new Map<string, { mark: string; words: Words }>();
const mineKey = (source: string, key: string) => `${source}/${key}`;

function parse(text: string | null): Record<string, string> {
  try {
    const raw: unknown = JSON.parse(text ?? "null");
    return Object.fromEntries(Object.entries(raw ?? {}).filter((e): e is [string, string] => typeof e[1] === "string"));
  } catch {
    return {};
  }
}

/**
 * Whether a key holds a list with a place for each part or comment. Every tab writes into the one list, so it is always
 * read from storage: this page's own older list would throw away what another tab added.
 */
const isList = (key: string) => key.endsWith(".spots") || key.endsWith(".comments");

function read(source: string, key: string): Words {
  const own = mine.get(mineKey(source, key));
  if (own?.mark === markOf(source)) return own.words;
  return parse(words.read(source, "answer", key) ?? oldAnswer(key));
}

/** In storage, words on their way count as failed: if the page closes now, nobody knows if they arrived. False without room. */
function store(source: string, key: string, { sending, ...answer }: Words, mark: string): boolean {
  return words.keep(source, "answer", key, JSON.stringify(sending ? { ...answer, failed: "1" } : answer), signInAt(mark));
}

function keep(source: string, key: string, answer: Words, mark: string): void {
  if (Object.values(answer).some(Boolean)) {
    const kept = store(source, key, answer, mark);
    if (kept && isList(key)) mine.delete(mineKey(source, key));
    else mine.set(mineKey(source, key), { mark, words: answer });
  } else {
    // What another tab wrote under this key meanwhile is not this page's to throw away. Words this page still holds from
    // an earlier sign-in say nothing about that.
    const held = mine.get(mineKey(source, key));
    const own = held?.mark === mark ? held : undefined;
    mine.delete(mineKey(source, key));
    if (!own || sameWords(parse(words.read(source, "answer", key)), own.words)) words.drop(source, "answer", key);
  }
  dropOldAnswer(key);
  for (const f of listeners) f();
}

/** The sources this page wrote something for, also where the browser had no room for it. */
export const writtenFor = (): string[] => [...new Set([...mine.keys()].map((at) => at.slice(0, at.indexOf("/"))))];

/** Everything written for a source and not sent. A key comes twice when this page and the browser's storage both have words. */
export function allAnswers(source: string): [string, Words][] {
  const at = mineKey(source, "");
  const mark = markOf(source);
  const own = [...mine].filter(([k, o]) => k.startsWith(at) && o.mark === mark);
  const old = source === HOME ? oldAnswers().map((k) => k.slice(OLD_ANSWERS.length)) : [];
  return [
    ...own.map(([k, o]): [string, Words] => [k.slice(at.length), o.words]),
    ...words.all(source, "answer").map(([key, text]): [string, Words] => [key, parse(text)]),
    ...old.map((key): [string, Words] => [key, parse(oldAnswer(key))]),
  ];
}

/** Another tab sent or threw away its words: this page's own stay, unless they were the same. */
function goneElsewhere(e: StorageEvent): void {
  if (!e.key || e.newValue !== null) return;
  for (const [at, own] of mine) {
    const slash = at.indexOf("/");
    const [source, key] = [at.slice(0, slash), at.slice(slash + 1)];
    if (e.key !== words.nameOf(source, "answer", key) || own.mark !== markOf(source)) continue;
    if (sameWords(parse(e.oldValue), own.words)) mine.delete(at);
    else store(source, key, own.words, own.mark);
    for (const f of listeners) f();
  }
}
window.addEventListener("storage", goneElsewhere);
// What another tab keeps, for example in its queue, shows here too.
window.addEventListener("storage", (e) => {
  if (e.key?.includes("/answer/")) for (const f of listeners) f();
});

/** The answers written in the source on screen. */
export interface Answers {
  /** The words kept under this key; empty when there are none. */
  read: (key: string) => Words;
  /** Keeps the words under this key; with none left the key goes. Nothing is kept once the person has signed out. */
  keep: (key: string, answer: Words, spot?: Spot) => void;
  /** Keeps words while they are sent (sendWords). */
  whileSending: (key: string, sent: Words) => (answer: Words) => void;
}

export function useAnswers(): Answers {
  const source = useServices().source?.id ?? HOME;
  return useMemo(() => {
    const mark = markOf(source);
    const answers: Answers = {
      ...onSpots({
        read: (key) => read(source, key),
        keep: (key, answer) => {
          if (markOf(source) === mark) keep(source, key, answer, mark);
        },
      }),
      whileSending: (key, sent) =>
        keepWhileSending(
          () => answers.read(key),
          (w) => answers.keep(key, w),
          sent,
        ),
    };
    return answers;
  }, [source]);
}

/** Runs one send at a time over all tabs, where the browser can (not on plain http). */
export function aloneInBrowser<T>(name: string, run: () => Promise<T>): Promise<T> {
  return navigator.locks ? navigator.locks.request(name, run) : run();
}

export function subscribeAnswers(f: () => void): () => void {
  listeners.add(f);
  return () => void listeners.delete(f);
}

/**
 * What was written for the version on screen and can't be sent any more, with viewsOnly also the comments on any version.
 * owner is given on somebody else's artifact;
 * unknownOwner says nothing and clears nothing yet: whether an answer is yours decides what goes.
 */
export function useUnsent(view: ThreadView, postId?: string, owner?: Membership["owner"], viewsOnly = false): Unsent[] {
  const answers = useAnswers();
  const find = useCallback(
    () => (owner === unknownOwner ? { unsent: [], arrived: [] } : leftWords(view, answers.read, postId, owner, viewsOnly)),
    [view, answers, postId, owner, viewsOnly],
  );
  const snapshot = useSyncExternalStore(subscribeAnswers, () => {
    const { unsent, arrived } = find();
    return `${unsent.map((u) => u.key + u.text).join()}:${arrived.join()}:${arrivedSpots(view, answers.read).join()}`;
  });
  useEffect(() => {
    for (const key of find().arrived) answers.keep(key, {});
    settleSpots(view, answers);
  }, [find, view, answers, snapshot]);
  return find().unsent;
}
