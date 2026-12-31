import { useEffect, useRef, useState } from "react";
import { AppState, Linking } from "react-native";
import { pictureToast, pictureWords, readPictures, savePictures, serverAdminUrl, watchUsage, type UsageView } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { openExport } from "../../lib/exportPage";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { PickSheet } from "../../ui/PickSheet";
import { Gap } from "../../ui/SettingPage";
import { breaksAtDots, SettingRow } from "../../ui/SettingRow";
import { useHomePassword } from "./useHomePassword";
import { knowFacts, usedFacts } from "./serverFacts";
import { useLoadError } from "./settingsErrors";
import { useServerInfo } from "./useServerInfo";

const W = S.phoneSettings;

const PICTURES = [
  { value: "small", label: pictureWords.small },
  { value: "sharp", label: pictureWords.sharp },
] as const;

const KEEP = [
  { value: "0", label: W.forever },
  { value: "90", label: W.days(90) },
  { value: "30", label: W.days(30) },
] as const;

/** One choice the server keeps: read again when the app is back in front, and one change at a time. */
function useChoice(key: string, read: () => Promise<string | undefined>, write: (value: string) => Promise<string>) {
  const [value, setValue] = useState<string>();
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const saving = useRef(false);
  useLoadError(key, loadError);
  const latest = useRef(read);
  latest.current = read;
  const { client } = useApp();
  // The web or another phone can change it too.
  useEffect(() => {
    let live = true;
    const load = () =>
      void latest.current().then(
        (now) => {
          if (!live) return;
          if (!saving.current) setValue(now);
          setLoadError("");
        },
        (e: unknown) => live && setLoadError(errorText(e)),
      );
    load();
    const sub = AppState.addEventListener("change", (st) => st === "active" && load());
    return () => {
      live = false;
      sub.remove();
    };
  }, [client]);
  // Of two on their way, the first could answer last and show what isn't saved.
  const choose = async (next: string) => {
    if (saving.current) return;
    saving.current = true;
    const was = value;
    setValue(next);
    setBusy(true);
    setError("");
    try {
      setValue(await write(next));
    } catch (e) {
      setValue(was);
      setError(errorText(e));
    } finally {
      saving.current = false;
      setBusy(false);
    }
  };
  return { value, error, busy, choose: (next: string) => void choose(next) };
}

/** A source's settings → Server: where and what it is, what it stores and how, and what only its web app does. */
export function ServerPage() {
  const { client, sync, serverUrl } = useApp();
  const { toast } = useShell();
  const info = useServerInfo();
  const [usage, setUsage] = useState<UsageView | null>();
  const [open, setOpen] = useState<"pictures" | "keep">();
  useEffect(() => {
    const watch = watchUsage(client, sync?.onChange, (now) => {
      setUsage(now);
      if (now) knowFacts(client, usedFacts(now));
    });
    const sub = AppState.addEventListener("change", (state) => state === "active" && watch.load());
    return () => {
      sub.remove();
      watch.stop();
    };
  }, [client, sync]);

  const pictures = useChoice(
    "pictures",
    () =>
      readPictures(client).then(
        (sharp) => (sharp ? "sharp" : "small"),
        (e: unknown) => {
          // A server from before the choice: then it isn't shown.
          if (e instanceof ApiError && e.status === 404) return undefined;
          throw e;
        },
      ),
    async (value) => {
      const sharp = await savePictures(client, value === "sharp");
      toast(pictureToast(sharp));
      return sharp ? "sharp" : "small";
    },
  );
  const keep = useChoice(
    "retention",
    async () => String((await client.call("retention")).archived_days),
    async (value) => String((await client.call("retention-set", { body: { archived_days: Number(value) } })).archived_days),
  );
  const kept = KEEP.find((k) => k.value === keep.value) ?? KEEP[0];
  const homePassword = useHomePassword(info?.caps.mode === "local" && info.role === "owner");
  return (
    <>
      <CellGroup>
        <SettingRow title={W.address} value={breaksAtDots(new URL(serverUrl).host)} testID="server-address" />
        {info?.version ? <SettingRow title={W.version} value={info.version} testID="server-version" /> : null}
        {usage ? <SettingRow title={W.storage} value={usage.storage} bad={usage.near.bytes} testID="storage" /> : null}
        {usage?.near.artifacts ? <SettingRow title={W.artifacts} value={usage.rows[0]?.value} bad testID="artifacts" /> : null}
      </CellGroup>
      {usage?.room ? <Note>{usage.room}</Note> : null}
      <Gap />
      {pictures.value || keep.value || homePassword ? (
        <>
          <CellGroup>
            {pictures.value ? (
              <SettingRow
                title={W.pictures}
                value={PICTURES.find((p) => p.value === pictures.value)?.label}
                chevron
                onPress={() => setOpen("pictures")}
                testID="row-pictures"
              />
            ) : null}
            {keep.value ? (
              <SettingRow title={W.keepArchived} value={kept.label} chevron onPress={() => setOpen("keep")} testID="row-keep" />
            ) : null}
            {homePassword}
          </CellGroup>
          <Gap />
        </>
      ) : null}
      <CellGroup>
        {info?.visible.serverAdmin ? (
          <SettingRow title={W.serverAdmin} out onPress={() => void Linking.openURL(serverAdminUrl(serverUrl))} testID="server-admin" />
        ) : null}
        <SettingRow title={W.export} out onPress={() => openExport(serverUrl)} testID="export" />
      </CellGroup>
      <PickSheet<string>
        visible={open === "pictures"}
        title={W.pictures}
        options={PICTURES}
        value={pictures.value}
        disabled={pictures.busy}
        onPick={pictures.choose}
        onClose={() => setOpen(undefined)}
        error={pictures.error}
      />
      <PickSheet<string>
        visible={open === "keep"}
        title={W.keepArchived}
        options={KEEP}
        value={kept.value}
        disabled={keep.busy}
        onPick={keep.choose}
        onClose={() => setOpen(undefined)}
        error={keep.error}
      />
    </>
  );
}
