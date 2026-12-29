import { Cell } from "./Cell";
import { CellGroup } from "./CellGroup";
import type { IconName } from "./icons";
import { Sheet } from "./Sheet";
import { SheetItem } from "./SheetItem";

/** One thing a menu does. */
export interface MenuItem {
  icon: IconName;
  label: string;
  hint?: string;
  /** What a screen reader says instead of the label and the hint. */
  said?: string;
  danger?: boolean;
  testID?: string;
  run: () => void;
}

/** The menu of a row, from the bottom of the screen: it closes, then does what was picked. A text alone says why something is missing. */
export function MenuSheet(props: {
  visible: boolean;
  title: string;
  items: (MenuItem | string | false | undefined)[];
  onClose: () => void;
  testID: string;
}) {
  return (
    <Sheet visible={props.visible} title={props.title} onClose={props.onClose} testID={props.testID}>
      <CellGroup>
        {props.items.map((item) =>
          !item ? null : typeof item === "string" ? (
            <Cell key={item} title={item} />
          ) : (
            <SheetItem
              key={item.label}
              icon={item.icon}
              label={item.label}
              hint={item.hint}
              said={item.said}
              danger={item.danger}
              testID={item.testID}
              onPress={() => {
                props.onClose();
                item.run();
              }}
            />
          ),
        )}
      </CellGroup>
    </Sheet>
  );
}
