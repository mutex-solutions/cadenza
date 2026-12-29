/** What you can do to a copy you sent: keep it up to date, update it when it is behind, remove it; or try one again that was not confirmed. */
import { serverNow } from "@cadenza/app-transport";
import { useState } from "react";
import { NameLine, shareAgain, syncHint, type CopyWords } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";

export function CopyControls({ copy, words, onChanged }: { copy: SentCopy; words: CopyWords; onChanged: () => void }) {
  const { client } = useServices();
  // One at a time, sharing again too: removing a copy that is on its way out would cross with it. False: nothing happened.
  const act = useAction(async (f: () => Promise<unknown>) => {
    if ((await f()) !== false) onChanged();
  });
  const [line] = useState(() => new NameLine(client));
  const toPerson = copy.audience !== "public";
  const again = async () => (toPerson ? !!(await line.go((as) => shareAgain(client, copy, as))) : shareAgain(client, copy));
  // Turning Keep up to date on for a copy that is behind, and removing one, each ask first.
  const [asking, setAsking] = useState<"sync" | "remove" | null>(null);
  const id = copy.id;
  const unsent = words.unconfirmed && !words.disconnected;
  // Only a confirmed copy on a connected source takes changes.
  const changes = !words.disconnected && !words.unconfirmed;
  const synced = copy.sync === "auto";
  const hint = syncHint(copy, "New versions go to the copy on their own.");
  const newest = copy.version + copy.behind;
  // A canvas's copy takes new text ten quiet minutes after the last change.
  const waits = synced && !!copy.waits_until && copy.waits_until > serverNow();
  const remove = copy.audience === "public" ? "Unpublish" : "Take back";
  const setSync = (sync: boolean) => void act.run(() => client.call("copy-sync", { params: { id }, body: { sync } }));
  const toggleSync = () => {
    if (!synced && copy.behind > 0) setAsking("sync");
    else setSync(!synced);
  };
  const confirm = () => {
    setAsking(null);
    if (asking === "sync") setSync(true);
    else void act.run(() => client.call("copy-remove", { params: { id } }));
  };
  return (
    <>
      {changes && copy.audience !== "link" && (
        <div className="share-sync">
          <span>
            Keep up to date
            <small>{waits ? "Updates 10 min after the last change." : hint}</small>
          </span>
          <Switch on={synced} label={`Keep the copy ${words.where} up to date`} onToggle={toggleSync} disabled={act.busy} />
        </div>
      )}
      {unsent && toPerson && !asking && <SeenAs line={line} kind="send" host={copy.host_id} />}
      {asking ? (
        <div className="share-ask" role="group" aria-label={asking === "sync" ? "Keep up to date" : remove}>
          <p>{asking === "sync" ? `Keep up to date will update this copy to version ${newest}.` : words.removeAsk}</p>
          <div className="share-acts">
            <Button variant={asking === "sync" ? "link" : "link-danger"} disabled={act.busy} onClick={confirm}>
              {asking === "sync" ? "Turn on" : remove}
            </Button>
            <Button variant="link" onClick={() => setAsking(null)}>
              Cancel
            </Button>
          </div>
        </div>
      ) : (
        <div className="share-acts">
          {unsent && (
            <Button
              variant="link"
              disabled={act.busy}
              aria-label={`Try again: the copy ${words.where}`}
              onClick={() => void act.run(again)}
            >
              Try again
            </Button>
          )}
          {waits && changes && (
            <Button variant="link" disabled={act.busy} onClick={() => void act.run(() => client.call("copy-update", { params: { id } }))}>
              Update now
            </Button>
          )}
          {copy.behind > 0 && !waits && changes && (
            <Button variant="link" disabled={act.busy} onClick={() => void act.run(() => client.call("copy-update", { params: { id } }))}>
              Update to version {newest}
            </Button>
          )}
          <Button variant="link-danger" disabled={act.busy} onClick={() => setAsking("remove")}>
            {remove}
          </Button>
        </div>
      )}
      <ErrorText error={act.error} />
    </>
  );
}
