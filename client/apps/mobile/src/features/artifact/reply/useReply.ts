/** Shared state for a reply form: text, busy, error, files and sending. */
import { useEffect, useMemo, useRef, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import {
  answerWords,
  artifactsBody,
  holdsWords,
  onDevice,
  saidIn,
  sameWords,
  sendWords,
  TakenBackError,
  type Words,
} from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { useSendError } from "../../../app/useWhenBack";
import { useApp } from "../../../context";
import { wordsPlace } from "../attach/attaching";
import { useAttached } from "../attach/useAttached";
import { useWords, useWordsStore } from "../useWords";

/** Gives a comment its id and resolves once that is on the phone: only then may it leave. */
type OnceKept = <B extends object>(body: B) => Promise<B & { send_id: string }>;

/** The text is kept under key until it is sent, as the answer cards keep it: a note beside a choice, or plain text. */
export function useReply(onSent: () => void, key: string, field: "note" | "text") {
  const { client } = useApp();
  const store = useWordsStore();
  const [words, keep, whileSending] = useWords(key);
  const text = words[field] ?? "";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useSendError(saidIn(words));
  const attached = useAttached(
    useMemo(() => wordsPlace(store, key), [store, key]),
    () => setError(""),
  );

  /** The comment that left last, until its outcome is known. */
  const left = useRef<{ arrived?: boolean }>(undefined);
  useEffect(() => {
    if (!left.current || words.send_id || holdsWords(words)) return;
    // The artifact showed that it arrived.
    left.current.arrived = true;
    left.current = undefined;
    setError("");
  }, [words, setError]);

  async function run(
    action: (client: Client, files: FileRef[], text: string, once: OnceKept, more: { artifacts?: string[] }) => Promise<void>,
  ) {
    setBusy(true);
    setError("");
    const going: NonNullable<typeof left.current> = {};
    try {
      const files = attached.files.length ? await attached.settle() : [];
      const sending = { ...words, files: store.read(key).files };
      // Words written while a file still went up are not the ones being sent, and stay as they are.
      const keepSent = sameWords(store.read(key), sending) ? whileSending(sending) : () => undefined;
      await sendWords(keepSent, sending, async (once) => {
        const kept: OnceKept = async (body) => {
          const sent = once(body);
          left.current = going;
          await onDevice(store);
          return sent;
        };
        try {
          await action(client, files, text.trim(), kept, artifactsBody(sending));
        } catch (err) {
          if (err instanceof TakenBackError) left.current = undefined;
          throw err;
        }
      });
      left.current = undefined;
      attached.sent();
      onSent();
    } catch (err) {
      if (!going.arrived) setError(err);
    } finally {
      setBusy(false);
    }
  }

  async function quietly(action: (client: Client) => Promise<void>) {
    setBusy(true);
    try {
      await action(client);
      onSent();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  }

  /** Changed words are new ones: the send on its way, or that failed, was of others. Emptied, the comment was thrown away. */
  const write = (change: Words) => {
    const next = { ...words, ...change, sending: undefined, failed: undefined };
    keep(holdsWords(next) ? next : { ...next, send_id: undefined, body: undefined });
  };
  const hint = words.failed && !error && !busy ? answerWords.notSentYet : "";
  return { words, keep, write, hint, text, setText: (t: string) => write({ [field]: t }), busy, error, attached, run, quietly };
}
