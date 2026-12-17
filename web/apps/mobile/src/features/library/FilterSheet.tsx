import { StyleSheet, Text } from "react-native";
import { ALSO_OPTIONS, EMPTY_FILTER, pick, WHO_OPTIONS, type LibraryFilter, type SourceLibrary } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
import { whereOptions, whereValue } from "./where";

/** Filter ▾ on the phone: Who, Where (a source or one of its machines) and Also, as a sheet (R91). */
export function FilterSheet(props: {
  visible: boolean;
  filter: LibraryFilter;
  libs: SourceLibrary[];
  onChange: (f: LibraryFilter) => void;
  onClose: () => void;
}) {
  const { colors } = useTheme();
  const f = props.filter;
  const current = whereValue(f.where);
  const label = (text: string) => (
    <Text accessibilityRole="header" style={[styles.label, { color: colors.muted }]}>
      {text}
    </Text>
  );
  return (
    <Sheet visible={props.visible} title={S.library.filter} onClose={props.onClose} testID="filter-sheet">
      {label(S.library.who)}
      {WHO_OPTIONS.map((o) => (
        <SheetItem key={o.id} kind="radio" label={o.label} checked={f.who === o.id} onPress={() => props.onChange(pick(f, "who", o.id))} />
      ))}
      {label(S.library.where)}
      {whereOptions(props.libs).map((o) => (
        <SheetItem
          key={o.value}
          kind="radio"
          label={o.label}
          hint={o.disabled ? "Signed out" : undefined}
          disabled={o.disabled}
          checked={current === o.value}
          onPress={() => props.onChange(pick(f, "where", o.value))}
        />
      ))}
      {label(S.library.also)}
      {ALSO_OPTIONS.map((o) => (
        <SheetItem
          key={o.id}
          kind="switch"
          label={o.label}
          hint={o.hint}
          checked={f.also.includes(o.id)}
          onPress={() => props.onChange(pick(f, "also", o.id))}
        />
      ))}
      <SheetItem label={S.library.clear} onPress={() => props.onChange({ ...EMPTY_FILTER, q: f.q })} />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  label: { fontFamily: MONO, fontSize: 13, fontWeight: "700", paddingHorizontal: 8, paddingTop: 12, paddingBottom: 2 },
});
