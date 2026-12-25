/** Photos picked or taken for one reply (up to 10), with the reason the last pick failed. */
import { useState } from "react";
import { sharpChoice } from "@cadenza/app-state";
import type { Client, UploadItem } from "@cadenza/app-transport";
import { errorText } from "../../../context";
import { pickPhotos } from "../../../native/photos";

/** onAdded runs when photos were added. */
export function usePhotos(client: Client, onAdded: () => void) {
  const [photos, setPhotos] = useState<UploadItem[]>([]);
  const [error, setError] = useState("");
  async function add(source: "library" | "camera") {
    try {
      const more = await pickPhotos(source, sharpChoice(client));
      setPhotos((p) => [...p, ...more].slice(0, 10));
      if (more.length) onAdded();
      setError("");
    } catch (err) {
      setError(errorText(err));
    }
  }
  return { photos, setPhotos, error, add };
}
