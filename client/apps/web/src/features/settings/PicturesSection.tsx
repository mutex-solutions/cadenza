import { useCallback, useEffect, useState } from "react";
import { pictureToast, pictureWords as W, readPictures, savePictures } from "@cadenza/app-state";
import { ErrorText, Segmented, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { Say } from "./Notice.tsx";

const CHOICES = [
  { value: "small", label: W.small },
  { value: "sharp", label: W.sharp },
];

/** Settings → Pictures: whether new PNG pictures stay sharp. The account keeps the choice, so agents follow it. */
export function PicturesSection({ say }: { say: Say }) {
  const { client } = useServices();
  const [sharp, setSharp] = useState<boolean | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    readPictures(client).then(setSharp, setLoadError);
  }, [client]);
  // Another tab or the phone can change the choice, so look again when this tab is back in front.
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);
  const set = useAction(async (keep: boolean) => {
    const saved = await savePictures(client, keep);
    setSharp(saved);
    say(pictureToast(saved));
  });
  return (
    <section className="set-section" aria-labelledby="set-pictures">
      <h2 id="set-pictures" className="set-lbl">
        {W.title}
      </h2>
      <Segmented
        label={W.title}
        options={CHOICES}
        value={sharp === null ? "" : sharp ? "sharp" : "small"}
        disabled={sharp === null}
        busy={set.busy}
        onChange={(v) => void set.run(v === "sharp")}
      />
      {loadError ? <ErrorText error={loadError} onRetry={load} /> : <ErrorText error={set.error} />}
      {sharp !== null && <p className="set-note">{sharp ? W.sharpNote : W.smallNote}</p>}
      <p className="set-note">{W.scope}</p>
    </section>
  );
}
