/** Settings → Notes: whether a new canvas follows the access level or starts for you only. Settings sync carries it. */
import { noteWords } from "@cadenza/app-state";
import { Segmented } from "@cadenza/ui-web";
import { notesStartPref } from "../../app/notePrefs.ts";

const OPTIONS = [
  { value: "level", label: noteWords.followLevel },
  { value: "owner", label: noteWords.onlyYou },
] as const;

export function NotesSection() {
  const start = notesStartPref.use();
  return (
    <section className="set-section" aria-labelledby="set-notes">
      <h2 id="set-notes" className="set-lbl">
        Notes
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            {noteWords.startAs}
            <small>
              {start === "owner"
                ? "A new canvas is hidden from agents until you open it up under Who can read this."
                : "A new canvas is read by the agents your access level allows, while you write it."}
            </small>
          </span>
          <Segmented label={noteWords.startAs} options={OPTIONS} value={start} onChange={(v) => notesStartPref.set(v)} small />
        </li>
      </ul>
    </section>
  );
}
