/** Settings → Text size (test guide look-text) and Appearance: kept on this device, as in the mock. */
import { APPEARANCES, type Appearance } from "@cadenza/tokens";
import { Segmented } from "@cadenza/ui-web";
import { applyTextSize, textSizePref } from "../../app/prefs.ts";
import { setLook, useLook } from "../../theme/look.ts";

const SIZES = [
  { value: "s", label: "Small" },
  { value: "m", label: "Default" },
  { value: "l", label: "Large" },
] as const;

const LOOKS = APPEARANCES.map((a) => ({ value: a.id, label: a.name }));

export function TextSizeSection() {
  const size = textSizePref.use();
  const look = useLook();
  return (
    <>
      <section className="set-section" aria-labelledby="set-text-size">
        <h2 id="set-text-size" className="set-lbl">
          Text size
        </h2>
        <Segmented
          label="Text size"
          options={SIZES}
          value={size}
          onChange={(v) => {
            textSizePref.set(v);
            applyTextSize(v);
          }}
        />
      </section>
      <section className="set-section" aria-labelledby="set-appearance">
        <h2 id="set-appearance" className="set-lbl">
          Appearance
        </h2>
        <Segmented<Appearance>
          label="Appearance"
          options={LOOKS}
          value={look.appearance}
          onChange={(appearance) => setLook({ appearance })}
        />
      </section>
    </>
  );
}
