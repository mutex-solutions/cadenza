/** One copy of an artifact you sent: where it went, its state, and Update, Keep in sync and Remove. */
import { useState } from "react";
import { behindLabel, copyStateLabel, copyWhere } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function CopyRow({ copy, onChanged }: { copy: SentCopy; onChanged: () => void }) {
  const { client } = useServices();
  const act = useAction(async (f: () => Promise<unknown>) => {
    await f();
    onChanged();
  });
  const [confirmSync, setConfirmSync] = useState(false);
  const id = copy.id;
  const behind = behindLabel(copy);
  const removed = copy.state === "removed";
  const synced = copy.sync === "auto";
  const latest = copy.version + copy.behind;
  const toggleSync = () => {
    if (!synced && copy.behind > 0) {
      setConfirmSync(true);
      return;
    }
    void act.run(() => client.call("copy-sync", { params: { id }, body: { sync: !synced } }));
  };
  const confirmTurnOn = () => {
    setConfirmSync(false);
    void act.run(() => client.call("copy-sync", { params: { id }, body: { sync: true } }));
  };
  // The mock names the host on each control: "Keep the copy on Mutex share in sync".
  const where = copy.host ? `on ${copy.host}` : "";
  return (
    <li className="cz-dest">
      <div className="cz-dest-h">
        <span className="ico" aria-hidden="true">
          <Icon name={copy.audience === "public" ? "globe" : "people"} size={19} />
        </span>
        <span className="tx">
          <b>{copyWhere(copy)}</b>
          <small>
            {copyStateLabel(copy)} · v{copy.version}
            {!removed && ` · ${behind || "up to date"}`}
            {copy.sent_by && ` · sent by ${copy.sent_by}`}
          </small>
        </span>
      </div>
      {copy.link && !removed && (
        <a className="cz-mono" href={copy.link} target="_blank" rel="noreferrer">
          {copy.link}
        </a>
      )}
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
          <span className="cz-switch-row">
            <span>Keep in sync</span>
            <button
              type="button"
              role="switch"
              aria-checked={synced}
              aria-label={where ? `Keep the copy ${where} in sync` : "Keep the copy in sync"}
              className="cz-switch"
              disabled={act.busy}
              onClick={toggleSync}
            />
          </span>
          <button
            type="button"
            className="cz-btn"
            disabled={act.busy}
            onClick={() => void act.run(() => client.call("copy-remove", { params: { id } }))}
          >
            {copy.audience === "public" && copy.host ? `Remove copy from ${copy.host}` : "Remove"}
          </button>
        </div>
      )}
      {confirmSync && (
        <div className="cz-dest-h">
          <small>Keep in sync will update this copy to version {latest}.</small>
          <span className="row">
            <button type="button" className="cz-btn" disabled={act.busy} onClick={confirmTurnOn}>
              Turn on
            </button>
            <button type="button" className="cz-btn" onClick={() => setConfirmSync(false)}>
              Cancel
            </button>
          </span>
        </div>
      )}
      <ErrorText error={act.error} />
    </li>
  );
}
