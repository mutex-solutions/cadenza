import { APPEARANCES, FONT_PAIRS, SCHEMES, type Appearance } from "@cadenza/tokens";
import { S } from "@cadenza/strings";
import { MenuItem, Segmented } from "@cadenza/ui-web";
import { setLook, useLook } from "../../theme/look.ts";

/**
 * Theme, a sub-page of the library ⋯ menu (the mock's theme sheet): Appearance
 * as a segmented control, the ten colour schemes named for the current mode
 * with their swatches, and the font pairs shown in their own face. A choice
 * applies at once; the menu stays open to compare.
 */
export function ThemeMenu({ onBack }: { onBack: () => void }) {
  const look = useLook();
  const dark = document.documentElement.getAttribute("data-mode") === "dark";
  return (
    <>
      <MenuItem onSelect={onBack}>‹ {S.menu.back}</MenuItem>
      <div className="theme-appearance">
        <span>{S.menu.appearance}</span>
        <Segmented<Appearance>
          label={S.menu.appearance}
          small
          options={APPEARANCES.map((a) => ({ value: a.id, label: a.name }))}
          value={look.appearance}
          onChange={(appearance) => setLook({ appearance })}
        />
      </div>
      <hr />
      {SCHEMES.map((s) => {
        const c = (dark ? s.dark : s.light).colors;
        return (
          <MenuItem
            key={s.id}
            checked={look.style === "terminal" && look.scheme === s.id}
            icon={
              <span className="swatch" aria-hidden="true">
                {[c.sheet, c.pencil, c.a1, c.a2, c.a3].map((x, i) => (
                  <i key={i} style={{ background: x }} />
                ))}
              </span>
            }
            onSelect={() => setLook({ scheme: s.id, style: "terminal" })}
          >
            {dark ? s.dark.name : s.light.name}
          </MenuItem>
        );
      })}
      <hr />
      {FONT_PAIRS.map((f) => (
        <MenuItem
          key={f.id}
          checked={look.font === f.id}
          icon={
            <span className="theme-aa" style={{ fontFamily: f.mono }} aria-hidden="true">
              Aa
            </span>
          }
          onSelect={() => setLook({ font: f.id })}
        >
          {f.name}
        </MenuItem>
      ))}
    </>
  );
}
