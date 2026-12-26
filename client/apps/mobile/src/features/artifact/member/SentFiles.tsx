import { createContext, useContext, useState } from "react";
import { StyleSheet, View } from "react-native";
import type { FileRef } from "@cadenza/app-transport/api";
import { useApp } from "../../../context";
import { openLocalFile } from "../../../native/shareFile";
import { LinkButton } from "../../../ui/LinkButton";
import { Note } from "../../../ui/Note";
import { localFile } from "../useFilesOut";

/** The id of somebody else's artifact, whose files the server gives only through it; undefined on your own. */
export const FilesOf = createContext<string | undefined>(undefined);

/** The files that went with a comment or an answer in somebody else's artifact; a tap opens one. */
export function SentFiles({ files }: { files?: FileRef[] }) {
  const of = useContext(FilesOf);
  const { files: kept } = useApp();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  if (!files?.length) return null;
  const open = async ({ sha256, name, type, size }: FileRef) => {
    setBusy(true);
    setFailed("");
    try {
      const hints = { [sha256]: { name, type, size, of } };
      const f = await localFile(
        sha256,
        hints,
        (sha) => kept.get(sha, hints),
        (sha) => kept.copy(sha, hints),
      );
      await openLocalFile(f.uri, f.name, f.type);
    } catch {
      setFailed(name);
    } finally {
      setBusy(false);
    }
  };
  return (
    <View style={styles.files}>
      {files.map((f) => (
        <LinkButton key={f.sha256} label={f.name} accessibilityLabel={`Open ${f.name}`} disabled={busy} onPress={() => void open(f)} />
      ))}
      {failed ? <Note tone="error">{`${failed} can't be opened right now. Try again later.`}</Note> : null}
    </View>
  );
}

const styles = StyleSheet.create({ files: { alignItems: "flex-start" } });
