import { useState } from "react";
import { FONT_PAIRS, TEXT_SIZES, type TextSize } from "@cadenza/tokens";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { APPEARANCES, useTheme, type Appearance } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { PickSheet } from "../../ui/PickSheet";
import { Segmented } from "../../ui/Segmented";
import { Gap, SettingLabel, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SwatchPicker } from "../../ui/SwatchPicker";
import { schemeNames, STYLE_SWATCHES } from "./lookOptions";

const W = S.phoneSettings;
const FONTS = FONT_PAIRS.map((f) => ({ value: f.id, label: f.name }));

/** Settings → Appearance: light or dark, the size of text, the style, and what the style Terminal takes. */
export function AppearancePage() {
  const { scheme } = useTheme();
  const { nav, appearance, setAppearance, look, setLook } = useShell();
  const [sheet, setSheet] = useState<"colours" | "font">();
  const colours = schemeNames(scheme);
  return (
    <SettingPage title={W.appearance} onBack={() => nav({ type: "pop" })} testID="appearance-page">
      <SettingLabel first>{W.theme}</SettingLabel>
      <Segmented<Appearance> stack label={W.theme} options={APPEARANCES} value={appearance} onChange={setAppearance} testID="appearance" />
      <SettingLabel>{W.textSize}</SettingLabel>
      <Segmented<TextSize>
        stack
        label={W.textSize}
        options={TEXT_SIZES.map((t) => ({ value: t.id, label: t.name }))}
        value={look.textSize}
        onChange={(textSize) => setLook({ textSize })}
        testID="text-size"
      />
      <SettingLabel>{W.style}</SettingLabel>
      <SwatchPicker options={STYLE_SWATCHES} value={look.style} onChange={(style) => setLook({ style })} testID="style" />
      {look.style === "terminal" ? (
        <>
          <Gap />
          <CellGroup>
            <SettingRow
              title={W.colours}
              value={colours.find((c) => c.value === look.scheme)?.label}
              chevron
              onPress={() => setSheet("colours")}
              testID="row-colours"
            />
            <SettingRow
              title={W.font}
              value={FONTS.find((f) => f.value === look.font)?.label}
              chevron
              onPress={() => setSheet("font")}
              testID="row-font"
            />
          </CellGroup>
        </>
      ) : null}
      <PickSheet
        visible={sheet === "colours"}
        title={W.colours}
        options={colours}
        value={look.scheme}
        onPick={(id) => setLook({ scheme: id })}
        onClose={() => setSheet(undefined)}
      />
      {/* A new pick restarts the app to apply it. */}
      <PickSheet
        visible={sheet === "font"}
        title={W.font}
        options={FONTS}
        value={look.font}
        onPick={(font) => setLook({ font })}
        onClose={() => setSheet(undefined)}
      />
    </SettingPage>
  );
}
