/** A place a public link can live: named with its address, with Create link. */
import { StyleSheet, View } from "react-native";
import { newCopySync, type ShareRow } from "@cadenza/app-state";
import { useApp } from "../../context";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { ShareDest } from "./ShareDest";
import { useAct } from "./useAct";

export function CreateLink({
  id,
  version,
  latest,
  row,
  onDone,
}: {
  id: string;
  /** The version to share; omitted means the latest. */
  version?: number;
  latest?: number;
  row: Extract<ShareRow, { kind: "create" }>;
  onDone: () => void;
}) {
  const { client, sourceId } = useApp();
  const [syncNew] = useSyncNewCopies(sourceId);
  const act = useAct(onDone);
  const create = () =>
    act.run(async () => {
      // A Public source that has made no public link yet sets itself up as a destination first.
      const hostId = row.hostId || (await client.call("share-host-here")).id;
      await client.call("copy-publish", {
        params: { id },
        body: { host_id: hostId, sync: newCopySync(syncNew, version, latest), version },
      });
    });
  return (
    <ShareDest icon="globe" title={row.title} address={row.address} line={row.line} last={row.last}>
      <View style={styles.acts}>
        <Button
          title="Create link"
          kind={row.start ? "primary" : "secondary"}
          size="small"
          busy={act.busy}
          accessibilityLabel={`Create link on ${row.name}`}
          onPress={() => void create()}
          testID={`share-create-${row.hostId || "here"}`}
        />
      </View>
      {act.error ? <Note tone="error">{act.error}</Note> : null}
    </ShareDest>
  );
}

const styles = StyleSheet.create({
  acts: { flexDirection: "row" },
});
