import { useEffect, useState } from "react";
import { Linking, View } from "react-native";
import { AGENTS_ARCHIVE } from "@cadenza/app-state";
import { useApp, errorText } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { SheetItem } from "../../ui/SheetItem";
import { DeleteAccountSheet } from "./DeleteAccountSheet";
import { useLoadError } from "./settingsErrors";

const KEEP = [
  { value: "0", label: "Forever" },
  { value: "90", label: "90 days" },
  { value: "30", label: "30 days" },
] as const;

/** Settings → Data: archive retention, whose work agents may archive, the way to the export and Delete account (never for the server's owner). */
export function DataSection(props: { title: string; webUrl: string; role?: string }) {
  const { client } = useApp();
  const [days, setDays] = useState<string | null>(null);
  // Undefined on a server from before agents could archive: then there is nothing to set.
  const [others, setOthers] = useState<boolean>();
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  // One change at a time: of two on their way, the first could answer last and show what isn't saved.
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const ownError = useLoadError("retention", loadError);

  useEffect(() => {
    client.call("retention").then(
      (r) => {
        setDays(String(r.archived_days));
        setOthers(r.agents_archive_others);
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
  }, [client]);

  async function keep(v: string) {
    const was = days;
    setDays(v);
    setSaving(true);
    setError("");
    try {
      setDays(String((await client.call("retention-set", { body: { archived_days: Number(v) } })).archived_days));
    } catch (e) {
      setDays(was);
      setError(errorText(e));
    } finally {
      setSaving(false);
    }
  }

  async function letAgents(on: boolean) {
    setOthers(on);
    setSaving(true);
    setError("");
    try {
      setOthers((await client.call("retention-set", { body: { agents_archive_others: on } })).agents_archive_others);
    } catch (e) {
      setOthers(!on);
      setError(errorText(e));
    } finally {
      setSaving(false);
    }
  }

  const exportAll = () => void Linking.openURL(`${new URL(props.webUrl).origin}/settings/data`);

  if (days === null) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const value = KEEP.some((k) => k.value === days) ? days : "0";
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <Note>Keep archived artifacts</Note>
      <Segmented
        label="Keep archived artifacts"
        options={KEEP}
        value={value}
        disabled={saving}
        onChange={(v) => void keep(v)}
        testID="retention"
      />
      {others === undefined ? null : (
        <CellGroup style={{ marginTop: 10 }}>
          <SheetItem
            kind="switch"
            label={AGENTS_ARCHIVE.label}
            hint={AGENTS_ARCHIVE.hint}
            checked={others}
            disabled={saving}
            testID="agents-archive"
            onPress={() => void letAgents(!others)}
          />
        </CellGroup>
      )}
      <CellGroup style={{ marginTop: 10 }}>
        <Cell
          title="Open export in browser"
          sub="Export this source there: artifacts, files, versions, access you gave and settings in one file. Notes on this phone only aren't included."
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
