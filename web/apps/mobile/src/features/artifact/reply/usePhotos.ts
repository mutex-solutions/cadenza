/** Photos picked or taken for one reply (up to 10), with the reason the last pick failed. */
import { useState } from "react";
import type { UploadItem } from "@cadenza/app-transport";
import { errorText } from "../../../context";
import { pickPhotos } from "../../../native/photos";

export function usePhotos() {
  const [photos, setPhotos] = useState<UploadItem[]>([]);
  const [error, setError] = useState("");
  async function add(source: "library" | "camera") {
    try {
      const more = await pickPhotos(source);
      setPhotos((p) => [...p, ...more].slice(0, 10));
      setError("");
    } catch (err) {
      setError(errorText(err));
    }
  }
  return { photos, setPhotos, error, add };
}
