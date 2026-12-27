/** Settings → Notes: whether a new note starts for you only or agents see its title. Settings sync carries it. */
import { noteWords } from "@cadenza/app-state";
import { Segmented } from "@cadenza/ui-web";
import { notesStartPref } from "../../app/notePrefs.ts";

const OPTIONS = [
  { value: "owner", label: noteWords.onlyYou, icon: "me" },
  { value: "level", label: noteWords.seeTitle, icon: "agents" },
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
            {noteWords.newNotes}
            <small>{start === "owner" ? noteWords.onlyYouHint : noteWords.seeTitleHint}</small>
          </span>
          <Segmented label={noteWords.newNotes} options={OPTIONS} value={start} onChange={(v) => notesStartPref.set(v)} small />
        </li>
      </ul>
    </section>
  );
}
