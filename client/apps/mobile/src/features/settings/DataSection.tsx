import { useEffect, useState } from "react";
import { Linking, View } from "react-native";
import { useApp, errorText } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { DeleteAccountSheet } from "./DeleteAccountSheet";
import { useLoadError } from "./settingsErrors";

const KEEP = [
  { value: "0", label: "Keep forever" },
  { value: "90", label: "90 days" },
  { value: "30", label: "30 days" },
] as const;

/**
 * Settings → Data (the mock's Data): how long archived artifacts stay, and
 * Export everything, which downloads one file through the web app, and
 * Delete account (not for the server's owner, whose account always stays).
 */
export function DataSection(props: { title: string; webUrl: string; role?: string }) {
  const { client } = useApp();
  const [days, setDays] = useState<string | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState(false);
  const ownError = useLoadError("retention", loadError);

  useEffect(() => {
    client.call("retention").then(
      (r) => {
        setDays(String(r.archived_days));
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
  }, [client]);

  async function keep(v: string) {
    const was = days;
    setDays(v);
    setError("");
    try {
      setDays(String((await client.call("retention-set", { body: { archived_days: Number(v) } })).archived_days));
    } catch (e) {
      setDays(was);
      setError(errorText(e));
    }
  }

  const exportAll = () => void Linking.openURL(`${new URL(props.webUrl).origin}/settings/data`);

  if (days === null) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const value = KEEP.some((k) => k.value === days) ? days : "0";
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <Segmented label="Keep archived artifacts" options={KEEP} value={value} onChange={(v) => void keep(v)} testID="retention" />
      <CellGroup style={{ marginTop: 10 }}>
        <Cell
          title="Export everything"
          sub="Artifacts, files, versions, permissions, contacts and settings in one file. Opens in your browser."
          chevron
          onPress={exportAll}
        />
        {props.role && props.role !== "owner" ? (
          <Cell title="Delete account" tone="danger" onPress={() => setDeleting(true)} testID="delete-account" />
        ) : null}
      </CellGroup>
      <DeleteAccountSheet visible={deleting} onClose={() => setDeleting(false)} onExport={exportAll} />
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
