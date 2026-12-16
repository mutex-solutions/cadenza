/** Settings → Text size (test guide look-text): Small, Default or Large, kept on this device. */
import { applyTextSize, textSizePref } from "../../app/prefs.ts";

const SIZES = [
  { value: "s", label: "Small" },
  { value: "m", label: "Default" },
  { value: "l", label: "Large" },
] as const;

export function TextSizeSection() {
  const size = textSizePref.use();
  return (
    <section className="set-section" aria-labelledby="set-text-size">
      <h2 id="set-text-size" className="set-lbl">
        Text size
      </h2>
      <div className="set-seg" role="radiogroup" aria-labelledby="set-text-size">
        {SIZES.map((s) => (
          <button
            key={s.value}
            type="button"
            role="radio"
            aria-checked={size === s.value}
            onClick={() => {
              textSizePref.set(s.value);
              applyTextSize(s.value);
            }}
          >
            {s.label}
          </button>
        ))}
      </div>
    </section>
  );
}
