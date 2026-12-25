import { useState } from "react";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import {
  ACCESS_LEVELS,
  AGENTS_EDIT,
  agentsEditChangedMessage,
  agentsEditTitle,
  grantedArtifacts,
  levelChangedMessage,
  narrowingNote,
  type SettingsState,
  type SettingsStore,
} from "@cadenza/app-state";
import { AlsoLinks } from "../sharing/AlsoLinks.tsx";
import type { Say } from "./Notice.tsx";
import { PermissionsDialog } from "./PermissionsDialog.tsx";

/**
 * Settings → Access: the four levels, and what stays readable after narrowing. While a choice is saved the others do
 * nothing; they are not disabled, which would take the keyboard's focus away.
 */
export function AccessSection({ store, state, say }: { store: SettingsStore; state: SettingsState; say: Say }) {
  const [note, setNote] = useState<string | null>(null);
  const [reviewing, setReviewing] = useState<"all" | "kept" | null>(null);
  const change = useAction(async (n: number) => {
    const was = await store.setLevel(n);
    setNote(narrowingNote(was, n, grantedArtifacts(store.getState().grants)));
    say(levelChangedMessage(n), () => {
      setNote(null);
      void store.setLevel(was);
    });
  });
  const edit = useAction(async (value: string) => {
    const was = await store.setAgentsEdit(value);
    say(agentsEditChangedMessage(value), was ? () => void store.setAgentsEdit(was) : undefined);
  });
  return (
    <section className="set-section" aria-labelledby="set-access">
      <h2 id="set-access" className="set-lbl">
        Access
      </h2>
      <Button block className="set-wide-btn" onClick={() => setReviewing("all")}>
        Review all permissions
      </Button>
      <fieldset className="set-radios" aria-busy={change.busy}>
        <legend className="sr-only">What agents can read without asking</legend>
        {ACCESS_LEVELS.map((l) => (
          <label key={l.n} className="set-radio">
            <input type="radio" name="access-level" checked={state.level === l.n} onChange={() => !change.busy && void change.run(l.n)} />
            <span>
              {l.n}. {l.title}
              <small>{l.help}</small>
            </span>
          </label>
        ))}
      </fieldset>
      <ErrorText error={change.error} />
      {note && (
        <p className="set-note">
          {note}{" "}
          <button type="button" className="set-link" onClick={() => setReviewing("kept")}>
            Review
          </button>
        </p>
      )}
      <p className="set-note">Agents always read what they made. Anything else needs your OK once.</p>
      <AlsoLinks about="many" className="set-note" />
      {state.agentsEdit && <h3 className="set-lbl">{agentsEditTitle}</h3>}
      {state.agentsEdit && (
        <fieldset className="set-radios" aria-busy={edit.busy}>
          <legend className="sr-only">{agentsEditTitle}</legend>
          {AGENTS_EDIT.map((c) => (
            <label key={c.value} className="set-radio">
              <input
                type="radio"
                name="agents-edit"
                checked={state.agentsEdit === c.value}
                onChange={() => !edit.busy && void edit.run(c.value)}
              />
              <span>
                {c.title}
                <small>{c.help}</small>
              </span>
            </label>
          ))}
        </fieldset>
      )}
      <ErrorText error={edit.error} />
      {reviewing && (
        <PermissionsDialog store={store} state={state} say={say} afterNarrowing={reviewing === "kept"} onClose={() => setReviewing(null)} />
      )}
    </section>
  );
}
