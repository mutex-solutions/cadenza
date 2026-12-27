import { useEffect, useState } from "react";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** Asks for the new name of a row. */
export function RenameSheet(props: {
  visible: boolean;
  /** The name it has now; empty when it has none. */
  name: string;
  busy: boolean;
  error: string;
  disabled?: boolean;
  onSave: (name: string) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState("");
  useEffect(() => setName(props.visible ? props.name : ""), [props.visible, props.name]);
  return (
    <Sheet visible={props.visible} title="Rename" onClose={props.onClose} testID="rename-sheet">
      <Field label="Name" value={name} onChangeText={setName} autoCorrect={false} testID="rename-title" />
      {props.error ? <Note tone="error">{props.error}</Note> : null}
      <Button
        title="Save"
        kind="primary"
        busy={props.busy}
        disabled={!name.trim() || name.trim() === props.name || props.disabled}
        onPress={() => props.onSave(name.trim())}
        testID="rename-save"
      />
    </Sheet>
  );
}
