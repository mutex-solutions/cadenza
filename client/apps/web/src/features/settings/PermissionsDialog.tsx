import { errorLine } from "@cadenza/app-transport";
import { grantRemovedMessage, groupGrants, levelTitle, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import type { Grant } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { Dialog } from "./Dialog.tsx";
import type { Say } from "./Notice.tsx";

/** Every permission given beyond the level, grouped by machine and session, each with Remove. */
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
  /** Opened from the note after narrowing the level ("Still readable"). */
  afterNarrowing?: boolean;
}) {
  const groups = groupGrants(state.grants, state);
  const remove = useAction(async (grant: Grant, title: string) => {
    const still = await store.removeGrant(grant.id);
    say(grantRemovedMessage(title, still), () => void store.restoreGrant(grant).catch((e: unknown) => say(errorLine(e))));
  });
  return (
    <Dialog title={afterNarrowing ? "Still readable" : "Access you gave"} onClose={onClose}>
      <p className="set-hint">
        {afterNarrowing
          ? "Lowering your access level doesn't remove access you gave. Open one to change it."
          : `What agents can read beyond your access level (${levelTitle(state.level)}), because you allowed it.`}
      </p>
      {state.loaded && !state.error && groups.length === 0 && <p className="set-hint">Nothing beyond your access level.</p>}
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
