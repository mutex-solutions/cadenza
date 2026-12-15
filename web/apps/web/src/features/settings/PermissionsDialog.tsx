import { grantRemovedMessage, groupGrants, levelTitle, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import { Link } from "../../app/router.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Dialog } from "./Dialog.tsx";
import type { Say } from "./Notice.tsx";

/** Every permission given beyond the level, grouped by machine and session, each with Remove (R80). */
export function PermissionsDialog({
  store,
  state,
  say,
  onClose,
}: {
  store: SettingsStore;
  state: SettingsState;
  say: Say;
  onClose: () => void;
}) {
  const groups = groupGrants(state.grants, state);
  const remove = useAction(async (id: string, title: string) => {
    await store.removeGrant(id);
    say(grantRemovedMessage(title));
  });
  return (
    <Dialog title="All permissions" onClose={onClose}>
      <p className="set-hint">Everything agents can read beyond the level ({levelTitle(state.level)}), because you allowed it.</p>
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
                  onClick={() => void remove.run(r.grant.id, r.title)}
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
