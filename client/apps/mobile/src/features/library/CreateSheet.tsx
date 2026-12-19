import { StyleSheet, Text } from "react-native";
import { MONO, useTheme } from "../../theme";
import { OptionCard } from "../../ui/OptionCard";
import { Sheet } from "../../ui/Sheet";

/** + on the library (the mock's Add): take a photo or video, upload files, or open a link someone sent you. */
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
      <OptionCard
        icon="camera"
        title="Take a photo or video"
        hint="Uploads it straight away. Only you can see it until you allow an agent."
        onPress={run(props.onCamera)}
      />
      <OptionCard
        icon="upload"
        title="Upload files"
        hint="Add one or more files. They stay together as one upload."
        onPress={run(props.onFiles)}
        testID="create-upload"
      />
      <OptionCard icon="globe" title="Open a link" hint="A Cadenza link someone sent you." onPress={run(props.onLink)} />
      <Text style={[styles.never, { color: colors.muted }]}>Agents can&apos;t read what you add until you allow it.</Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  never: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
