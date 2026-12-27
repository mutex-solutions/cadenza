/**
 * Under a people field: whom the server offers for what is typed. It knows the text and who is pressed, nothing of the
 * field, so one that takes several people uses it the same way.
 */
import { useEffect, useMemo, useRef, useSyncExternalStore, type ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { initials, offerLine, PeopleOffers, unchosenPeople } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** What fits between the field and the keyboard; typing one more letter finds the others. */
const MOST = 5;

export function OfferedPeople(props: {
  client: Client;
  /** What is typed for the next person; undefined while the field is not in use. */
  typed: string | undefined;
  /** Who is in the field already, as "@name": not offered again. */
  chosen?: readonly string[];
  /** The server's name, when the field can send through more than one. */
  server?: string;
  /** Whether only people you know are offered here, which the list then says. */
  known?: boolean;
  onPick: (address: string) => void;
  /** Shown while nobody is offered. */
  otherwise?: ReactNode;
}) {
  const { colors } = useTheme();
  const { client, typed } = props;
  const offers = useMemo(() => new PeopleOffers(client), [client]);
  const { people } = useSyncExternalStore(offers.subscribe, offers.getState);
  const count = props.chosen?.length ?? 0;
  const before = useRef(count);
  useEffect(() => {
    // What was typed became a person: the list was for finding them.
    const added = count > before.current && !typed;
    before.current = count;
    if (typed === undefined || added) offers.close();
    else offers.ask(typed);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- a person removed is no reason to ask
  }, [offers, typed]);
  useEffect(() => () => offers.close(), [offers]);
  const others = unchosenPeople(people, props.chosen);
  if (!others.length) return props.otherwise ?? null;
  return (
    <View testID="offered-people" style={styles.all}>
      <View style={[styles.list, { borderColor: colors.line, backgroundColor: colors.sheet }]}>
        {others.slice(0, MOST).map((p, i) => {
          const line = offerLine(p, props.server);
          return (
            <Pressable
              key={p.id}
              testID={`offer-${p.handle}`}
              accessibilityRole="button"
              accessibilityLabel={p.name ? `${p.name}, ${line}` : line}
              onPress={() => {
                offers.close();
                props.onPick(`@${p.handle}`);
              }}
              style={({ pressed }) => [
                styles.row,
                i ? { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.line } : null,
                pressed ? { backgroundColor: colors.sheet2 } : null,
              ]}
            >
              <Text style={[styles.badge, { color: colors.text, backgroundColor: colors.sheet2 }]}>{initials(p.name || p.handle)}</Text>
              <View style={styles.person}>
                {/* A display name can be any length; the @name says who it is, so that one is never cut. */}
                <Text numberOfLines={p.name ? 1 : undefined} style={[styles.name, { color: colors.text }]}>
                  {p.name || line}
                </Text>
                {p.name ? <Text style={[styles.line, { color: colors.muted }]}>{line}</Text> : null}
              </View>
            </Pressable>
          );
        })}
      </View>
      {props.known ? <Text style={[styles.line, { color: colors.muted }]}>{S.names.known}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  all: { gap: 8 },
  list: { borderWidth: 1, borderRadius: 12, overflow: "hidden" },
  badge: { fontFamily: MONO, fontSize: 13, textAlign: "center", minWidth: 32, paddingVertical: 6, borderRadius: 16 },
  person: { flex: 1 },
  row: { minHeight: 48, flexDirection: "row", alignItems: "center", gap: 10, paddingHorizontal: 12, paddingVertical: 6 },
  name: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  line: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
