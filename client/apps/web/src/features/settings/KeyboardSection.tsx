/** Settings → Keyboard (WCAG 2.1.4): single-key shortcuts on or off, and the list of every key. */
import { Icon, Switch } from "@cadenza/ui-web";
import { setKeysHelp } from "../../app/help.ts";
import { notesVimPref } from "../../app/notePrefs.ts";
import { singleKeysPref } from "../../app/prefs.ts";

export function KeyboardSection() {
  const single = singleKeysPref.use();
  const vim = notesVimPref.use();
  return (
    <section className="set-section" aria-labelledby="set-keyboard">
      <h2 id="set-keyboard" className="set-lbl">
        Keyboard
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            Single-key shortcuts
            <small>Keys like / and a, without ctrl. Turn off for speech input. ctrl K, ctrl Z, esc and the arrows always work.</small>
          </span>
          <Switch on={single} label="Single-key shortcuts" onToggle={() => singleKeysPref.set(!single)} />
        </li>
        <li className="set-cell">
          <span className="set-tx">
            Vim keys in the editor
            <small>Normal, insert and visual mode in canvases, as in Vim. :w saves, :q goes back. Needs a keyboard.</small>
          </span>
          <Switch on={vim} label="Vim keys in the editor" onToggle={() => notesVimPref.set(!vim)} />
        </li>
        <li>
          <button type="button" className="set-cell" onClick={() => setKeysHelp(true)}>
            <span className="set-tx">All keys</span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </button>
        </li>
      </ul>
    </section>
  );
}
