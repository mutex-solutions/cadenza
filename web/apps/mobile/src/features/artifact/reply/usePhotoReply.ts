/** Shared state for a reply form: text, busy, error, photos and sending. */
import { useState } from "react";
import { uploadFiles, type Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import { usePhotos } from "./usePhotos";

export function usePhotoReply(onSent: () => void) {
  const { client } = useApp();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ph = usePhotos();

  async function run(action: (client: Client, files: FileRef[], text: string) => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      const files = await uploadFiles(client, ph.photos);
      await action(client, files, text.trim());
      setText("");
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

  return { text, setText, busy, error, ph, run, quietly };
}
