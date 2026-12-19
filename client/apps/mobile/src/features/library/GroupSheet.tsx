import { GROUP_OPTIONS, type GroupBy } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** Group by: Machine, Author or None (plan §5.1). */
export function GroupSheet(props: { visible: boolean; value: GroupBy; onPick: (g: GroupBy) => void; onClose: () => void }) {
  return (
    <Sheet visible={props.visible} title={S.library.groupBy} onClose={props.onClose}>
      <CellGroup>
        {GROUP_OPTIONS.map((o) => (
          <SheetItem
            key={o.id}
            kind="radio"
            label={o.label}
            hint={o.hint}
            checked={props.value === o.id}
            onPress={() => {
              props.onPick(o.id);
              props.onClose();
            }}
          />
        ))}
      </CellGroup>
    </Sheet>
  );
}
