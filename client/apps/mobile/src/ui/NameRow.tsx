import { useEffect, useRef, useState } from "react";
import { StyleSheet } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../theme";
import { SettingRow } from "./SettingRow";
import { TextInput } from "./Text";
import { useLargeText } from "./useLargeText";

/** A row with a name to write over. It is kept once the field or the page is left; an empty one gives the old one back. */
export function NameRow(props: { name: string; onType?: (name: string) => void; onSave: (name: string) => void; testID: string }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const [typed, setTyped] = useState(props.name);
  // Renamed elsewhere meanwhile: that name counts, and leaving must not bring the old one back.
  useEffect(() => setTyped(props.name), [props.name]);
  const type = (text: string) => {
    setTyped(text);
    props.onType?.(text);
  };
  const keep = () => {
    const name = typed.trim();
    if (!name) type(props.name);
    else if (name !== props.name) props.onSave(name);
  };
  const last = useRef(keep);
  last.current = keep;
  useEffect(() => () => last.current(), []);
  return (
    <SettingRow
      title={S.phoneSettings.name}
      right={
        <TextInput
          value={typed}
          onChangeText={type}
          onEndEditing={keep}
          accessibilityLabel={S.phoneSettings.name}
          autoCorrect={false}
          style={[styles.input, large && styles.large, { color: colors.text, borderColor: colors.edge }]}
          testID={props.testID}
        />
      }
    />
  );
}

const styles = StyleSheet.create({
  input: {
    fontFamily: MONO,
    fontSize: 15,
    fontWeight: "600",
    minHeight: 44,
    width: 176,
    flexShrink: 1,
    borderWidth: 1,
    borderRadius: 10,
    paddingVertical: 0,
    paddingHorizontal: 11,
    textAlign: "right",
  },
  /** Too wide to stand beside the title on a phone: it goes under it. */
  large: { width: 280 },
});
