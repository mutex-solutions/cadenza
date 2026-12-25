import { useEffect, useRef, useState } from "react";
import { AppState, View } from "react-native";
import { pictureToast, pictureWords as W, readPictures, savePictures } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { useLoadError } from "./settingsErrors";

const CHOICES = [
  { value: "small", label: W.small },
  { value: "sharp", label: W.sharp },
] as const;

/**
 * Settings → Pictures: whether new PNG pictures stay sharp. The account keeps the choice, so agents follow it. A server
 * from before the choice shows nothing.
 */
export function PicturesSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [sharp, setSharp] = useState<boolean | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError("pictures", loadError);

  const saving = useRef(false);

  // The web or another phone can change the choice, so look again when the app is back in front.
  useEffect(() => {
    const load = () =>
      void readPictures(client).then(
        (keep) => {
          if (!saving.current) setSharp(keep);
          setLoadError("");
        },
        (e: unknown) => setLoadError(e instanceof ApiError && e.status === 404 ? "" : errorText(e)),
      );
    load();
    const sub = AppState.addEventListener("change", (st) => st === "active" && load());
    return () => sub.remove();
  }, [client]);

  // One choice at a time: two answers could come back in the other order.
  async function choose(keep: boolean) {
    if (saving.current) return;
    saving.current = true;
    const was = sharp;
    setSharp(keep);
    setError("");
    try {
      const saved = await savePictures(client, keep);
      setSharp(saved);
      toast(pictureToast(saved));
    } catch (e) {
      setSharp(was);
      setError(errorText(e));
    } finally {
      saving.current = false;
    }
  }

  if (sharp === null) return ownError ? <Note tone="error">{ownError}</Note> : null;
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <Segmented
        label={W.title}
        options={CHOICES}
        value={sharp ? "sharp" : "small"}
        onChange={(v) => void choose(v === "sharp")}
        testID="pictures"
      />
      {error ? <Note tone="error">{error}</Note> : null}
      <Note>{sharp ? W.sharpNote : W.smallNote}</Note>
      <Note>{W.scope}</Note>
    </View>
  );
}
