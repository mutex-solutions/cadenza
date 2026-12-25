/** Shared state for a reply form: text, busy, error, photos and sending. */
import { useState } from "react";
import { uploadFiles, type Client } from "@cadenza/app-transport";
import { answerWords, sendWords, type Words } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import { useWords } from "../useWords";
import { usePhotos } from "./usePhotos";

/** The text is kept under key until it is sent, as the answer cards keep it: a note beside a choice, or plain text. */
export function usePhotoReply(onSent: () => void, key: string, field: "note" | "text") {
  const { client } = useApp();
  const [words, keep, whileSending] = useWords(key);
  const text = words[field] ?? "";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ph = usePhotos(client);

  async function run(action: (client: Client, files: FileRef[], text: string) => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await sendWords(whileSending(words), words, async () => action(client, await uploadFiles(client, ph.photos), text.trim()));
      ph.setPhotos([]);
      onSent();
    } catch (err) {
      setError(errorText(err));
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

  /** Changed words are new ones: the send on its way, or that failed, was of others. */
  const write = (change: Words) => keep({ ...words, ...change, sending: undefined, failed: undefined });
  const hint = words.failed && !error && !busy ? answerWords.notSentYet : "";
  return { words, keep, write, hint, text, setText: (t: string) => write({ [field]: t }), busy, error, ph, run, quietly };
}
