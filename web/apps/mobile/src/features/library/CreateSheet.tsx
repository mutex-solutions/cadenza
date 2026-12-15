import { StyleSheet, Text } from "react-native";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";

/** + on the library (plan §5.7, §5.8): add a photo or files, or open a link someone sent you. */
export function CreateSheet(props: {
  visible: boolean;
  onClose: () => void;
  onCamera: () => void;
  onFiles: () => void;
  onLink: () => void;
}) {
  const { colors } = useTheme();
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <Sheet visible={props.visible} title="Add" onClose={props.onClose} testID="create-sheet">
      <SheetItem
        label="Take a photo or video"
        hint="Uploads it straight away. Only you can see it until you allow an agent."
        onPress={run(props.onCamera)}
      />
      <SheetItem
        label="Upload files"
        hint="Add one or more files. They stay together as one upload."
        onPress={run(props.onFiles)}
        testID="create-upload"
      />
      <SheetItem label="Open a link" hint="A Cadenza link someone sent you." onPress={run(props.onLink)} />
      <Text style={[styles.never, { color: colors.muted }]}>Agents can&apos;t read what you add until you allow it.</Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  never: { fontFamily: MONO, fontSize: 12, paddingHorizontal: 8, paddingTop: 8 },
});
