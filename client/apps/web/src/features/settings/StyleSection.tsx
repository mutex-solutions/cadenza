/**
 * Settings → Style (the mock's skin picker): six whole-app looks. Terminal also offers the colour scheme, named for
 * the current mode, and the font pair. Kept on this device, applied at once.
 */
import { FONT_PAIRS, SCHEMES, STYLES } from "@cadenza/tokens";
import { useServices } from "../../app/services.tsx";
import { setLook, useLook } from "../../theme/look.ts";

export function StyleSection() {
  const look = useLook();
  const { toaster } = useServices();
  const dark = document.documentElement.getAttribute("data-mode") === "dark";
  return (
    <section className="set-section" aria-labelledby="set-style">
      <h2 id="set-style" className="set-lbl">
        Style
      </h2>
      <div className="skins" role="group" aria-label="Style">
        {STYLES.map((s) => (
          <button
            key={s.id}
            type="button"
            className="skin-b"
            aria-pressed={look.style === s.id}
            onClick={() => (setLook({ style: s.id }), toaster.show(`Style: ${s.name}`))}
          >
            <span className="sw4" aria-hidden="true">
              {s.swatches.map((c, i) => (
                <i key={i} style={{ background: c }} />
              ))}
            </span>
            {s.name}
          </button>
        ))}
      </div>
      {look.style === "terminal" && (
        <>
          <h3 className="set-lbl">Colours</h3>
          <div className="skins terms" role="group" aria-label="Colours">
            {SCHEMES.map((s) => {
              const mode = dark ? s.dark : s.light;
              const c = mode.colors;
              return (
                <button
                  key={s.id}
                  type="button"
                  className="skin-b"
                  aria-pressed={look.scheme === s.id}
                  onClick={() => (setLook({ scheme: s.id }), toaster.show(`Colours: ${mode.name}`))}
                >
                  <span className="sw4" aria-hidden="true">
                    {[c.sheet, c.pencil, c.a1, c.a2, c.a3].map((x, i) => (
                      <i key={i} style={{ background: x }} />
                    ))}
                  </span>
                  {mode.name}
                </button>
              );
            })}
          </div>
          <h3 className="set-lbl">Font</h3>
          <div className="skins terms fonts" role="group" aria-label="Font">
            {FONT_PAIRS.map((f) => (
              <button
                key={f.id}
                type="button"
                className="skin-b tf"
                aria-pressed={look.font === f.id}
                onClick={() => (setLook({ font: f.id }), toaster.show(`Font: ${f.name}`))}
              >
                <span className="spec" style={{ fontFamily: f.mono }}>
                  ls ~/art
                  <i style={{ fontFamily: f.prose }}>Ship one-step checkout</i>
                </span>
                {f.name}
                <small>{f.note}</small>
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
