import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { OptionCard } from "../../ui/OptionCard";
import { Sheet } from "../../ui/Sheet";

/** How long a sheet takes to slide away before a system picker or another sheet can open. */
export const SHEET_GONE_MS = 450;

/** + on the library: a new canvas, a photo or video, files, or a link. Upload is always offered. */
export function CreateSheet(props: {
  visible: boolean;
  onClose: () => void;
  onTemplate?: () => void;
  onCanvas?: () => void;
  onCamera: () => void;
  onLibrary: () => void;
  onFiles: () => void;
  onLink: () => void;
  onOpenFile?: () => void;
}) {
  const { colors } = useTheme();
  // iOS won't present a picker while this sheet is still sliding away: start the action once it has gone.
  const run = (f: () => void) => () => {
    props.onClose();
    setTimeout(f, SHEET_GONE_MS);
  };
  return (
    <Sheet visible={props.visible} title="Add" onClose={props.onClose} testID="create-sheet">
      {props.onCanvas ? (
        <OptionCard
          icon="canvas"
          title="New note"
          hint="Write a page in Markdown and attach files inside it."
          onPress={run(props.onCanvas)}
          testID="create-canvas"
        />
      ) : null}
      {props.onTemplate ? (
        <OptionCard icon="canvas" title="From a template" hint="Pick a template or block. Starts empty." onPress={run(props.onTemplate)} />
      ) : null}
      <OptionCard
        icon="camera"
        title="Take a photo or video"
        hint="Only you can see it until you allow an agent."
        onPress={run(props.onCamera)}
        testID="create-camera"
      />
      <OptionCard
        icon="clip"
        title="Choose from photos"
        hint="One or more photos and videos from your library."
        onPress={run(props.onLibrary)}
        testID="create-photos"
      />
      <OptionCard
        icon="upload"
        title="Upload files"
        hint="Add one or more files. They stay together as one upload."
        onPress={run(props.onFiles)}
        testID="create-upload"
      />
      {props.onOpenFile ? (
        <OptionCard
          icon="upload"
          title="Open a .cadenza file"
          hint="An artifact someone exported for you."
          onPress={run(props.onOpenFile)}
          testID="create-open-file"
        />
      ) : null}
      <OptionCard icon="globe" title="Open a link" hint="A Cadenza link someone sent you." onPress={run(props.onLink)} />
      <Text style={[styles.never, { color: colors.muted }]}>
        Files and pages are only yours until you allow agents. How a note starts is under Settings → New notes.
      </Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  never: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
