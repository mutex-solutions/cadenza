/** One copy of an artifact you sent: where it went, its state, and Update, Keep in sync and Remove. */
import { behindLabel, copyStateLabel, copyWhere } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function CopyRow({ copy, onChanged }: { copy: SentCopy; onChanged: () => void }) {
  const { client } = useServices();
  const act = useAction(async (f: () => Promise<unknown>) => {
    await f();
    onChanged();
  });
  const id = copy.id;
  const behind = behindLabel(copy);
  const removed = copy.state === "removed";
  return (
    <li className="cz-dest">
      <div className="cz-dest-h">
        <b>{copyWhere(copy)}</b>
        <small>
          {copyStateLabel(copy)} · v{copy.version}
          {behind && ` · ${behind}`}
          {copy.sent_by && ` · sent by ${copy.sent_by}`}
        </small>
      </div>
      {copy.link && !removed && <input className="cz-field" readOnly value={copy.link} aria-label="Copy link" />}
      {!removed && (
        <div className="row">
          {behind && (
            <button
              type="button"
              className="cz-btn"
              disabled={act.busy}
              onClick={() => void act.run(() => client.call("copy-update", { params: { id } }))}
            >
              Update copy
            </button>
          )}
          <label>
            <input
              type="checkbox"
              checked={copy.sync === "auto"}
              disabled={act.busy}
              onChange={(e) => void act.run(() => client.call("copy-sync", { params: { id }, body: { sync: e.target.checked } }))}
            />{" "}
            Keep in sync
          </label>
          <button
            type="button"
            className="cz-btn"
            disabled={act.busy}
            onClick={() => void act.run(() => client.call("copy-remove", { params: { id } }))}
          >
            Remove
          </button>
        </div>
      )}
      <ErrorText error={act.error} />
    </li>
  );
}
