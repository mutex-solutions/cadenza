import { useId, useState, type KeyboardEvent } from "react";
import { flushSync } from "react-dom";
import { commands, type KeyId } from "@cadenza/keys";
import { S } from "@cadenza/strings";
import { composing, Dialog } from "@cadenza/ui-web";
import { setCommandBar } from "../help.ts";
import { useKeyRunner } from "../keys.tsx";
import { singleKeysPref } from "../prefs.ts";
import { useServices } from "../services.tsx";
import "./commandBar.css";

/** The command bar: every action this screen takes, by name. Type to narrow, ↑ ↓ to move, enter to run. */
export function CommandBar() {
  const id = useId();
  const { toaster } = useServices();
  const keys = useKeyRunner();
  // Read before the dialog takes focus: the action runs where the reader was.
  const [from] = useState(() => (document.activeElement instanceof HTMLElement ? document.activeElement : null));
  const [all] = useState(() => commands(singleKeysPref.get()).filter((c) => keys.has(c.id)));
  const [q, setQ] = useState("");
  const [at, setAt] = useState(0);
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = all.filter((c) => words.every((w) => c.label.toLowerCase().includes(w)));
  const picked = shown[Math.min(at, shown.length - 1)];

  const run = (cmd: KeyId) => {
    flushSync(() => setCommandBar(false));
    from?.focus();
    if (!keys.run(cmd)) toaster.show(S.keys.commandNothing);
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (composing(e.nativeEvent)) return;
    const move = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    if (move && shown.length) setAt((Math.min(at, shown.length - 1) + move + shown.length) % shown.length);
    else if (e.key === "Enter" && picked) run(picked.id);
    else return;
    e.preventDefault();
  };

  return (
    <Dialog title={S.keys.commands} onClose={() => setCommandBar(false)} className="cmdbox">
      <input
        type="text"
        className="field cmd-q"
        role="combobox"
        aria-label={S.keys.commandFind}
        aria-expanded="true"
        aria-controls={id}
        aria-activedescendant={picked ? `${id}-${picked.id}` : undefined}
        aria-autocomplete="list"
        placeholder={S.keys.commandFind}
        autoComplete="off"
        spellCheck={false}
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setAt(0);
        }}
        onKeyDown={onKey}
      />
      <ul id={id} className="cmd-l" role="listbox" aria-label={S.keys.commands}>
        {shown.map((c) => (
          // eslint-disable-next-line jsx-a11y/click-events-have-key-events -- the field above takes the keys for the list (WAI-ARIA combobox pattern)
          <li key={c.id} id={`${id}-${c.id}`} role="option" aria-selected={c === picked} className="cmd-r" onClick={() => run(c.id)}>
            <span>{c.label}</span>
            <span className="cmd-k">
              {c.keys.map((k) => (
                <kbd key={k} className="kh">
                  {k}
                </kbd>
              ))}
            </span>
          </li>
        ))}
      </ul>
      {shown.length === 0 && (
        <p className="help-n" role="status">
          {S.keys.commandNone}
        </p>
      )}
    </Dialog>
  );
}
