import { GROUP_OPTIONS, type GroupBy } from "@cadenza/core";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** Group by: Machine, Author or None (plan §5.1). */
export function GroupSheet(props: { visible: boolean; value: GroupBy; onPick: (g: GroupBy) => void; onClose: () => void }) {
  return (
    <Sheet visible={props.visible} title="Group by" onClose={props.onClose}>
      {GROUP_OPTIONS.map((o) => (
        <SheetItem
          key={o.value}
          kind="radio"
          label={o.label}
          hint={o.hint}
          checked={props.value === o.value}
          onPress={() => {
            props.onPick(o.value);
            props.onClose();
          }}
        />
      ))}
    </Sheet>
  );
}
