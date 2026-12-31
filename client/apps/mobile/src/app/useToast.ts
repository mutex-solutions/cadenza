/** The one message at the bottom of the app, and how long it stays. */
import { type Dispatch, type SetStateAction, useEffect, useState } from "react";
import { AccessibilityInfo } from "react-native";
import { sheetsOpen } from "../ui/sheetsOpen";
import type { Shell } from "./shell";

/** @internal */
export const TOAST_MS = 5000;
/** News waits this long for the answer to an Undo, at most. */
const UNDO_ANSWER_MS = 4000;

interface Message {
  text: string;
  undo?: () => void;
  open?: () => void;
  /** Something that happened by itself, not an answer to what you did. */
  news?: boolean;
  /** How long it stays, or zero until dismissed. */
  ms?: number;
}

interface ToastState {
  text: string;
  undo?: () => void;
  open?: () => void;
  /** Set on one that stays until it is closed. */
  close?: () => void;
}

/** One message at a time, each for a while. Pressing its button takes it away. */
function messages(show: Dispatch<SetStateAction<ToastState | null>>) {
  let now: Message | null = null;
  const waiting: Message[] = [];
  let undoing = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopWatching: (() => void) | undefined;
  const put = (m: Message | null) => {
    stopWatching?.();
    stopWatching = undefined;
    clearTimeout(timer);
    undoing = false;
    now = m;
    if (!m) return show(null);
    const state = { text: m.text, undo: m.undo && (() => undo(m)), open: m.open && (() => open(m)) };
    const close = () => now === m && next();
    show(m.ms === 0 ? { ...state, close } : state);
    // Said, not a live region: TalkBack stays silent about a live view that has just been added.
    AccessibilityInfo.announceForAccessibilityWithOptions(m.text, { queue: true });
    if (m.ms === 0) return;
    timer = setTimeout(next, m.ms ?? TOAST_MS);
    if (m.undo) void stayForReader(m, state);
  };
  // With a screen reader on, Undo comes after the whole screen, any number of swipes away: no time is long enough.
  const stayForReader = (m: Message, state: ToastState) =>
    AccessibilityInfo.isScreenReaderEnabled().then(
      (on) => {
        if (!on || now !== m || !m.undo) return;
        clearTimeout(timer);
        show({ ...state, close: () => now === m && next() });
      },
      () => undefined,
    );
  // Under a sheet nobody would see it, and it is said only once.
  const next = () => put(sheetsOpen.any() ? null : (waiting.shift() ?? null));
  const undo = (m: Message) => {
    if (now !== m || !m.undo) return;
    put(null);
    undoing = true;
    timer = setTimeout(next, UNDO_ANSWER_MS);
    m.undo();
  };
  const open = (m: Message) => {
    if (now !== m) return;
    next();
    m.open?.();
  };
  const toast: Shell["toast"] = (text, undo, ms, watchUndo) => {
    if (now?.news) waiting.unshift(now);
    const m: Message = { text, undo, ms };
    put(m);
    stopWatching = watchUndo?.(() => {
      if (now !== m || !m.undo) return;
      delete m.undo;
      show((state) => state && { ...state, undo: undefined });
    });
  };
  const news: Shell["news"] = (text, open, undo) => {
    const m = { text, open, undo, news: true };
    if (undoing || now?.undo || now?.news || sheetsOpen.any()) waiting.push(m);
    else put(m);
  };
  const uncovered = () => {
    if (!now && !undoing && waiting.length) next();
  };
  const stop = () => {
    clearTimeout(timer);
    stopWatching?.();
  };
  return { toast, news, uncovered, stop };
}

/**
 * The message at the bottom. A new one replaces the old, but news waits while there is an Undo, other news or an open
 * sheet, and comes back after a message that replaced it.
 */
export function useToast(): { toast: ToastState | null; show: Shell["toast"]; news: Shell["news"] } {
  const [toast, setToast] = useState<ToastState | null>(null);
  const [m] = useState(() => messages(setToast));
  useEffect(() => m.stop, [m]);
  useEffect(() => sheetsOpen.onClosed(m.uncovered), [m]);
  return { toast, show: m.toast, news: m.news };
}
