import { useCallback, useEffect, useRef, useState } from "react";
import { pictureToast, pictureWords as W, readPictures, savePictures } from "@cadenza/app-state";
import { ErrorText, Segmented, useAction } from "@cadenza/ui-web";
import { accountOf, read, SIGNED_IN } from "../../app/kept.ts";
import { useLatest } from "../../app/useLatest.ts";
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
  const reading = useRef<Promise<boolean> | null>(null);
  const wanted = useRef<boolean | null>(null);
  const begin = useLatest();
  const load = useCallback(() => {
    if (wanted.current !== null) return;
    const current = begin();
    setLoadError(null);
    reading.current = readPictures(client);
    reading.current.then(
      (value) => current() && setSharp(value),
      (error) => current() && setLoadError(error),
    );
  }, [begin, client]);
  // Another tab or the phone can change the choice, so look again when this tab is back in front.
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);
  const set = useAction(async () => {
    const account = accountOf(client);
    const signedIn = read(SIGNED_IN);
    const sameAccount = () => account === accountOf(client) && signedIn === read(SIGNED_IN);
    let confirmed = sharp;
    try {
      // A choice made before the first answer needs that answer for both a no-op and a rollback.
      if (confirmed === null) {
        try {
          confirmed = await (reading.current ?? readPictures(client));
        } catch (error) {
          setLoadError(error);
          return;
        }
        if (!sameAccount() || confirmed === wanted.current) return;
      }
      while (wanted.current !== null) {
        const sent = wanted.current;
        try {
          confirmed = await savePictures(client, sent);
        } catch (error) {
          if (sent === wanted.current) throw error;
        }
        if (!sameAccount()) return;
        if (sent === wanted.current && confirmed !== null) {
          say(pictureToast(confirmed));
          return;
        }
      }
    } finally {
      wanted.current = null;
      setSharp(confirmed);
    }
  });
  const pick = (keep: boolean) => {
    const saving = wanted.current !== null;
    wanted.current = keep;
    setSharp(keep);
    if (saving) return;
    begin(); // A refresh started before the choice must not put it back.
    setLoadError(null);
    void set.run();
  };
  return (
    <section className="set-section" aria-labelledby="set-pictures">
      <h2 id="set-pictures" className="set-lbl">
        {W.title}
      </h2>
      <Segmented
        label={W.title}
        options={CHOICES}
        value={sharp === null ? "" : sharp ? "sharp" : "small"}
        disabled={sharp === null && !!loadError}
        busy={(set.busy || (sharp === null && !loadError)) && "interactive"}
        onChange={(v) => pick(v === "sharp")}
      />
      {loadError ? <ErrorText error={loadError} onRetry={load} /> : <ErrorText error={set.error} />}
      {sharp !== null && <p className="set-note">{sharp ? W.sharpNote : W.smallNote}</p>}
      <p className="set-note">{W.scope}</p>
    </section>
  );
}
