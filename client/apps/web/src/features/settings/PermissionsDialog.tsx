import { grantRemovedMessage, groupGrants, levelTitle, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import type { Grant } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { Dialog } from "./Dialog.tsx";
import type { Say } from "./Notice.tsx";

/** Every permission given beyond the level, grouped by machine and session, each with Remove (R80). */
export function PermissionsDialog({
  store,
  state,
  say,
  onClose,
  afterNarrowing = false,
}: {
  store: SettingsStore;
  state: SettingsState;
  say: Say;
  onClose: () => void;
  /** Opened from the note after narrowing the level: the mock's "Still readable" sheet. */
  afterNarrowing?: boolean;
}) {
  const groups = groupGrants(state.grants, state);
  const remove = useAction(async (grant: Grant, title: string) => {
    await store.removeGrant(grant.id);
    say(
      grantRemovedMessage(title),
      () => void store.restoreGrant(grant).catch((e: unknown) => say(e instanceof Error ? e.message : String(e))),
    );
  });
  return (
    <Dialog title={afterNarrowing ? "Still readable" : "All permissions"} onClose={onClose}>
      <p className="set-hint">
        {afterNarrowing
          ? "Narrowing the level keeps permissions you gave. Open one to change who can read it."
          : `Everything agents can read beyond the level (${levelTitle(state.level)}), because you allowed it.`}
      </p>
      {groups.length === 0 && <p className="set-hint">Nothing beyond the level.</p>}
      {groups.map((g) => (
        <div key={g.who}>
          <h3 className="set-lbl">{g.who}</h3>
          <ul className="set-cells">
            {g.rows.map((r) => (
              <li key={r.grant.id} className="set-cell">
                <span className="set-tx">
                  <Link to={`/a/${encodeURIComponent(r.grant.artifact_id)}`}>{r.title}</Link>
                  <small>{r.how}</small>
                </span>
                <button
                  type="button"
                  className="set-link bad"
                  disabled={remove.busy}
                  onClick={() => void remove.run(r.grant, r.title)}
                  aria-label={`Remove ${g.who} from ${r.title}`}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
        </div>
      ))}
      <ErrorText error={remove.error} />
    </Dialog>
  );
}
