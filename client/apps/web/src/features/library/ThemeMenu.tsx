import { APPEARANCES, FONT_PAIRS, SCHEMES } from "@cadenza/tokens";
import { S } from "@cadenza/strings";
import { MenuItem } from "@cadenza/ui-web";
import { setLook, useLook } from "../../theme/look.ts";

/**
 * Theme, a sub-page of the library ⋯ menu (plan 5.5): Appearance, the ten
 * colour schemes named for the current mode, and the font pair. A choice
 * applies at once; the menu stays open to compare.
 */
export function ThemeMenu({ onBack }: { onBack: () => void }) {
  const look = useLook();
  const dark = document.documentElement.getAttribute("data-mode") === "dark";
  return (
    <>
      <MenuItem onSelect={onBack}>‹ {S.menu.back}</MenuItem>
      <div className="lbl">{S.menu.appearance}</div>
      {APPEARANCES.map((a) => (
        <MenuItem key={a.id} checked={look.appearance === a.id} onSelect={() => setLook({ appearance: a.id })}>
          {a.name}
        </MenuItem>
      ))}
      <div className="lbl">{S.menu.colours}</div>
      {SCHEMES.map((s) => {
        const c = (dark ? s.dark : s.light).colors;
        return (
          <MenuItem
            key={s.id}
            checked={look.style === "terminal" && look.scheme === s.id}
            onSelect={() => setLook({ scheme: s.id, style: "terminal" })}
          >
            <span className="swatch" aria-hidden="true">
              {[c.bg, c.pencil, c.a1, c.good].map((x, i) => (
                <i key={i} style={{ background: x }} />
              ))}
            </span>
            {dark ? s.dark.name : s.light.name}
          </MenuItem>
        );
      })}
      <div className="lbl">{S.menu.font}</div>
      {FONT_PAIRS.map((f) => (
        <MenuItem key={f.id} checked={look.font === f.id} hint={f.note} onSelect={() => setLook({ font: f.id })}>
          <span style={{ fontFamily: f.mono }}>{f.name}</span>
        </MenuItem>
      ))}
    </>
  );
}
