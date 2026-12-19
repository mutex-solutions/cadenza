import { useState } from "react";
import { FONT_PAIRS, SCHEMES } from "@cadenza/tokens";
import { APPEARANCES, useTheme, type Appearance, type LookPrefs } from "../../theme";
import { Cell } from "../../ui/Cell";
import { Segmented } from "../../ui/Segmented";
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
  look: LookPrefs;
  /** Picking colours here switches the style to Terminal, the one that takes them. */
  onLook: (l: Partial<LookPrefs>) => void;
  onSettings: () => void;
  onSources: () => void;
  sidebar?: { shown: boolean; toggle: () => void };
}) {
  const [theme, setTheme] = useState(false);
  const { scheme } = useTheme();
  const terminal = props.look.style === "terminal";
  const schemeName = SCHEMES.find((x) => x.id === props.look.scheme)?.[scheme].name;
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
          <Cell
            icon="sun"
            title="Appearance"
            right={
              <Segmented<Appearance> label="Appearance" options={APPEARANCES} value={props.appearance} onChange={props.onAppearance} />
            }
          />
        </CellGroup>
        <CellGroup>
          {SCHEMES.map((x) => (
            <SheetItem
              key={x.id}
              kind="radio"
              label={x[scheme].name}
              checked={terminal && props.look.scheme === x.id}
              onPress={() => props.onLook({ style: "terminal", scheme: x.id })}
              testID={`theme-${x.id}`}
            />
          ))}
        </CellGroup>
        <CellGroup>
          {FONT_PAIRS.map((f) => (
            <SheetItem
              key={f.id}
              kind="radio"
              label={f.name}
              checked={props.look.font === f.id}
              onPress={() => props.look.font !== f.id && props.onLook({ font: f.id })}
              testID={`theme-font-${f.id}`}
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
          hint={[
            terminal ? schemeName : "Style in Settings",
            FONT_PAIRS.find((f) => f.id === props.look.font)?.name.split(" ")[0],
            APPEARANCES.find((a) => a.value === props.appearance)?.label,
          ].join(" · ")}
          onPress={() => setTheme(true)}
        />
      </CellGroup>
    </Sheet>
  );
}
