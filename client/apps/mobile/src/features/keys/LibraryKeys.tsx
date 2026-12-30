/**
 * What is in use now, above the library. Nothing while no key is in use; but where there was a group, now or when the
 * library was last open, its room stays until the library is left, and says when it is empty.
 */
import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import type { Client } from "@cadenza/app-transport";
import { inUseRows, rowFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Icon } from "../../ui/Icon";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import { useKeyRequests } from "./KeyList";
import { KeyRow } from "./KeyRow";
import { useNow } from "./useNow";

/** Nobody looks at the time left here as on its own page. */
const READ_AGAIN_MS = 30_000;

/** sourceName: only where the library has several sources. room: the height the group had. onHeight: the one it has, or 0. */
export function LibraryKeys(props: {
  client: Client;
  sourceName?: string;
  onOpen: (id: string) => void;
  room: number;
  onHeight: (height: number) => void;
}) {
  const { colors } = useTheme();
  const { list, state } = useKeyRequests(props.client, READ_AGAIN_MS);
  const now = useNow();
  const { stopping, failed } = state;
  const rows = inUseRows(state.rows ?? []);
  const [tallest, setTallest] = useState(props.room);
  const { room, onHeight } = props;
  if (room > tallest) setTallest(room);
  const none = !!state.rows && !rows.length;
  useEffect(() => {
    if (none && room) onHeight(0);
  });
  if (!rows.length && !tallest) return null;
  if (!state.rows) return <View testID="keys-room" style={{ height: tallest }} />;
  const title = props.sourceName ? `${agentKeys.libraryGroup} · ${props.sourceName}` : agentKeys.libraryGroup;
  return (
    <View testID="library-keys" style={{ minHeight: tallest }}>
      <View
        testID="library-keys-group"
        style={styles.group}
        onLayout={(e) => rows.length && onHeight(Math.ceil(e.nativeEvent.layout.height))}
      >
        <View style={styles.head} accessible accessibilityRole="header" accessibilityLabel={title}>
          <Icon name="key" size={16} color={colors.accent} />
          <Text style={[styles.title, { color: colors.text }]}>{title}</Text>
        </View>
        {failed ? <Note tone="error">{errorText(failed)}</Note> : null}
        {rows.length ? (
          <CellGroup>
            {rows.map((known) => (
              <KeyRow
                key={known.row.id}
                face={rowFace(known, now, true)}
                onOpen={() => props.onOpen(known.row.id)}
                onStop={() => void list.stop(known.row.id)}
                stopping={stopping === known.row.id}
              />
            ))}
          </CellGroup>
        ) : (
          <Note>{agentKeys.emptyUse}</Note>
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  group: { paddingHorizontal: 16, paddingTop: 22 },
  head: { flexDirection: "row", alignItems: "center", gap: 8, paddingBottom: 10 },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500", flexShrink: 1 },
});
