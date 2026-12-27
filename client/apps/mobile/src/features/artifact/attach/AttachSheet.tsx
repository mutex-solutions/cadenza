import { useState } from "react";
import { attachWords } from "@cadenza/app-state";
import { CellGroup } from "../../../ui/CellGroup";
import { Note } from "../../../ui/Note";
import { Sheet } from "../../../ui/Sheet";
import { SheetItem } from "../../../ui/SheetItem";
import type { AttachFrom } from "./useAttached";

/** Where to attach from. It stays until the camera or picker is closed again: iOS opens none over a sheet that goes. */
export function AttachSheet(props: {
  visible: boolean;
  replace: boolean;
  onClose: () => void;
  onPick: (from: AttachFrom) => Promise<void>;
}) {
  const [picking, setPicking] = useState(false);
  const from = (what: AttachFrom) => {
    setPicking(true);
    void props.onPick(what).finally(() => {
      setPicking(false);
      props.onClose();
    });
  };
  return (
    <Sheet
      visible={props.visible}
      title={props.replace ? attachWords.attach : attachWords.library}
      onClose={props.onClose}
      testID="attach-sheet"
    >
      <CellGroup>
        <SheetItem testID="attach-camera" icon="camera" label={attachWords.camera} disabled={picking} onPress={() => from("camera")} />
        <SheetItem testID="attach-library" icon="image" label={attachWords.library} disabled={picking} onPress={() => from("library")} />
        {props.replace ? (
          <SheetItem testID="attach-files" icon="canvas" label={attachWords.files} disabled={picking} onPress={() => from("files")} />
        ) : null}
      </CellGroup>
      <Note>{attachWords.limits}</Note>
    </Sheet>
  );
}
