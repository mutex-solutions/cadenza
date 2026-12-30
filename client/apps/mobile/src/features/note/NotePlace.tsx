import { useState } from "react";
import { StyleSheet } from "react-native";
import { sourceHint, sourceWords } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { placesOf } from "../../lib/newPlace";
import { PHONE } from "../../lib/notes/store";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Chip } from "../../ui/Chip";
import { Icon } from "../../ui/Icon";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { Text } from "../../ui/Text";

const PHONE_ONLY = "This phone only";

/**
 * Where the note lives. An empty new note can still go anywhere, for this note only; one written on this phone
 * only can move to a source (`onMove`); any other stays where it is.
 */
export function NotePlace(props: { place: string; name: string | undefined; empty: boolean; disabled: boolean; onMove?: () => void }) {
  const { colors } = useTheme();
  const { sources, nav } = useShell();
  const [choosing, setChoosing] = useState(false);
  const places = placesOf(sources);
  const current = sources.list?.find((s) => s.id === props.place);
  const label = props.place === PHONE ? PHONE_ONLY : `In ${current ? sourceWords(sources.list, current) : (props.name ?? "")}`;
  const others = places.filter((p) => p.id !== props.place).length + (props.place === PHONE ? 0 : 1);
  const canChoose = props.empty && others > 0;
  if (!canChoose && !props.onMove) {
    return (
      <Text testID="note-place" style={[styles.where, { color: colors.muted }]}>
        {label}
      </Text>
    );
  }
  function choose(to: string) {
    setChoosing(false);
    if (to !== props.place) nav({ type: "replace", screen: { name: "canvas", source: to } });
  }
  return (
    <>
      <Chip
        testID="note-place"
        label={current ? `In ${current.name}` : label}
        hint={current && sourceHint(sources.list ?? [], current)}
        trailing={(c) => <Icon name="down" size={16} color={c} />}
        menu
        disabled={props.disabled}
        accessibilityLabel={canChoose ? `Keep this note in, ${label}` : `${label}, move to a source`}
        onPress={() => (canChoose ? setChoosing(true) : props.onMove?.())}
      />
      <Sheet visible={choosing} title="Keep this note in" onClose={() => setChoosing(false)} testID="note-places">
        <CellGroup>
          {places.map((p) => (
            <SheetItem
              key={p.id}
              kind="radio"
              label={p.name}
              hint={sourceHint(sources.list ?? places, p)}
              checked={p.id === props.place}
              onPress={() => choose(p.id)}
              testID={`note-place-${p.id}`}
            />
          ))}
          <SheetItem
            kind="radio"
            label={PHONE_ONLY}
            hint="It stays off every server, and no agent sees it, until you move it."
            checked={props.place === PHONE}
            onPress={() => choose(PHONE)}
            testID="note-place-phone"
          />
        </CellGroup>
      </Sheet>
    </>
  );
}

const styles = StyleSheet.create({ where: { fontFamily: MONO, fontSize: 13, lineHeight: 19 } });
