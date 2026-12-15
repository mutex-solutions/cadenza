import { StyleSheet, Text } from "react-native";
import { ALSO_OPTIONS, EMPTY_FILTER, pick, WHO_OPTIONS, type LibraryFilter, type SourceLibrary } from "@cadenza/core";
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
    <Sheet visible={props.visible} title="Filter" onClose={props.onClose} testID="filter-sheet">
      {label("Who")}
      {WHO_OPTIONS.map((o) => (
        <SheetItem
          key={o.value}
          kind="radio"
          label={o.label}
          checked={f.who === o.value}
          onPress={() => props.onChange(pick(f, "who", o.value))}
        />
      ))}
      {label("Where")}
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
      {label("Also")}
      {ALSO_OPTIONS.map((o) => (
        <SheetItem
          key={o.value}
          kind="switch"
          label={o.label}
          hint={o.hint}
          checked={f.also.includes(o.value)}
          onPress={() => props.onChange(pick(f, "also", o.value))}
        />
      ))}
      <SheetItem label="Clear" onPress={() => props.onChange({ ...EMPTY_FILTER, q: f.q })} />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  label: { fontFamily: MONO, fontSize: 13, fontWeight: "700", paddingHorizontal: 8, paddingTop: 12, paddingBottom: 2 },
});
