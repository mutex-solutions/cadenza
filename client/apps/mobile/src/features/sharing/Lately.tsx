/** The people you sent something to before, one tap from being in the field. Nobody else is offered: there is no search for people. */
import { useEffect, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { latelyGivenTo, type PeopleList } from "@cadenza/app-state";
import type { Person } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Chip } from "../../ui/Chip";
import { Text } from "../../ui/Text";

export function Lately({ people }: { people: PeopleList }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { boxes, busy } = useSyncExternalStore(people.subscribe, people.getState);
  const [known, setKnown] = useState<Person[]>([]);
  useEffect(() => {
    let live = true;
    client.call("people").then(
      // Only a help: without it the field takes everybody all the same.
      (p) => live && setKnown(latelyGivenTo(p)),
      () => undefined,
    );
    return () => void (live = false);
  }, [client]);
  const chosen = new Set(boxes.map((b) => b.name.toLowerCase()));
  const offered = known.filter((p) => !chosen.has(`@${p.handle}`.toLowerCase()));
  if (!offered.length) return null;
  return (
    <View style={styles.row} testID="lately">
      <Text style={[styles.lead, { color: colors.muted }]}>Lately:</Text>
      {offered.map((p) => (
        <Chip
          key={p.id}
          quiet
          label={p.name || `@${p.handle}`}
          accessibilityLabel={`Add @${p.handle}`}
          disabled={busy}
          onPress={() => people.put(`@${p.handle}`)}
        />
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 8, rowGap: 12 },
  lead: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
});
