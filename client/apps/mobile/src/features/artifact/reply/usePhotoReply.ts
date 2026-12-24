/** Shared state for a reply form: text, busy, error, photos and sending. */
import { useState } from "react";
import { uploadFiles, type Client } from "@cadenza/app-transport";
import { sendWords } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import { useWords } from "../useWords";
import { usePhotos } from "./usePhotos";

/** The text is kept under key until it is sent, as the answer cards keep it: a note beside a choice, or plain text. */
export function usePhotoReply(onSent: () => void, key: string, field: "note" | "text") {
  const { client } = useApp();
  const [words, keep] = useWords(key);
  const text = words[field] ?? "";
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ph = usePhotos();

  async function run(action: (client: Client, files: FileRef[], text: string) => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await sendWords(keep, words, async () => action(client, await uploadFiles(client, ph.photos), text.trim()));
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

  return { words, keep, text, setText: (t: string) => keep({ ...words, [field]: t }), busy, error, ph, run, quietly };
}
