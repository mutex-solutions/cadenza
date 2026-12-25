/** Shared state for a reply form: text, busy, error, photos and sending. */
import { useEffect, useRef, useState } from "react";
import { uploadFiles, type Client, type UploadItem } from "@cadenza/app-transport";
import { answerWords, holdsWords, onDevice, sameWords, sendWords, TakenBackError, type Words } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import { useWords, useWordsStore } from "../useWords";
import { usePhotos } from "./usePhotos";

/** Gives a comment its id and resolves once that is on the phone: only then may it leave. */
type OnceKept = <B extends object>(body: B) => Promise<B & { send_id: string }>;

/** The text is kept under key until it is sent, as the answer cards keep it: a note beside a choice, or plain text. */
export function usePhotoReply(onSent: () => void, key: string, field: "note" | "text") {
  const { client } = useApp();
  const store = useWordsStore();
  const [words, keep, whileSending] = useWords(key);
  const text = words[field] ?? "";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // With another photo it is another comment: that the last one arrived doesn't take these words.
  const ph = usePhotos(client, () => {
    const now = store.read(key);
    if (now.failed) store.keep(key, { ...now, failed: undefined });
  });
  const dropPhotos = (gone: readonly UploadItem[]) => ph.setPhotos((all) => all.filter((p) => !gone.includes(p)));

  /** The comment that left last, until its outcome is known. */
  const left = useRef<{ photos: readonly UploadItem[]; arrived?: boolean }>(undefined);
  useEffect(() => {
    if (!left.current || words.send_id || holdsWords(words)) return;
    // The artifact showed that it arrived: its photos went with it, and mustn't go out alone.
    left.current.arrived = true;
    dropPhotos(left.current.photos);
    left.current = undefined;
    setError("");
    // eslint-disable-next-line react-hooks/exhaustive-deps -- when the kept words change
  }, [words]);

  async function run(action: (client: Client, files: FileRef[], text: string, once: OnceKept) => Promise<void>) {
    setBusy(true);
    setError("");
    const { photos } = ph;
    const going: NonNullable<typeof left.current> = { photos };
    try {
      const files = await uploadFiles(client, photos);
      // Words written while the photos went up are not the ones being sent, and stay as they are.
      const keepSent = sameWords(store.read(key), words) ? whileSending(words) : () => undefined;
      await sendWords(keepSent, words, async (once) => {
        const kept: OnceKept = async (body) => {
          const sent = once(body);
          left.current = going;
          await onDevice(store);
          return sent;
        };
        try {
          await action(client, files, text.trim(), kept);
        } catch (err) {
          if (err instanceof TakenBackError) left.current = undefined;
          throw err;
        }
      });
      left.current = undefined;
      dropPhotos(photos);
      onSent();
    } catch (err) {
      if (!going.arrived) setError(errorText(err));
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
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  /** Changed words are new ones: the send on its way, or that failed, was of others. Emptied, the comment was thrown away. */
  const write = (change: Words) => {
    const next = { ...words, ...change, sending: undefined, failed: undefined };
    keep(holdsWords(next) || ph.photos.length ? next : { ...next, send_id: undefined, body: undefined });
  };
  const hint = words.failed && !error && !busy ? answerWords.notSentYet : "";
  return { words, keep, write, hint, text, setText: (t: string) => write({ [field]: t }), busy, error, ph, run, quietly };
}
