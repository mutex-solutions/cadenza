import { useState } from "react";
import { APPEARANCES, type Appearance } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/**
 * The library's ⋯ menu (plan §5.5): Settings, Sources, the sidebar on wide
 * screens, and Theme, which opens in place as a sub-page with Back.
 */
export function LibraryMenuSheet(props: {
  visible: boolean;
  onClose: () => void;
  appearance: Appearance;
  onAppearance: (a: Appearance) => void;
  onSettings: () => void;
  onSources: () => void;
  sidebar?: { shown: boolean; toggle: () => void };
}) {
  const [theme, setTheme] = useState(false);
  const close = () => {
    setTheme(false);
    props.onClose();
  };
  const run = (f: () => void) => () => {
    close();
    f();
  };
  if (theme) {
    return (
      <Sheet visible={props.visible} title="Theme" onClose={close}>
        <CellGroup>
          <SheetItem icon="back" label="‹ Back" onPress={() => setTheme(false)} />
        </CellGroup>
        <CellGroup>
          {APPEARANCES.map((a) => (
            <SheetItem
              key={a.value}
              kind="radio"
              label={a.label}
              checked={props.appearance === a.value}
              onPress={() => props.onAppearance(a.value)}
            />
          ))}
        </CellGroup>
      </Sheet>
    );
  }
  return (
    <Sheet visible={props.visible} title="Cadenza" onClose={close} testID="library-menu">
      <CellGroup>
        <SheetItem icon="server" label="Sources" hint="Your servers and the accounts you sign in to" onPress={run(props.onSources)} />
      </CellGroup>
      <CellGroup>
        <SheetItem icon="gear" label="Settings" onPress={run(props.onSettings)} testID="menu-settings" />
        {props.sidebar ? (
          <SheetItem icon="panel" label={props.sidebar.shown ? "Hide sidebar" : "Show sidebar"} onPress={run(props.sidebar.toggle)} />
        ) : null}
        <SheetItem
          icon="sun"
          label="Theme"
          hint={APPEARANCES.find((a) => a.value === props.appearance)?.label}
          onPress={() => setTheme(true)}
        />
      </CellGroup>
    </Sheet>
  );
}
