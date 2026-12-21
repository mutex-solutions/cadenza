/** What you can do to a copy you sent: keep it in sync, update it when it is behind, remove it. */
import { useState } from "react";
import type { CopyWords } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function CopyControls({ copy, words, onChanged }: { copy: SentCopy; words: CopyWords; onChanged: () => void }) {
  const { client } = useServices();
  const act = useAction(async (f: () => Promise<unknown>) => {
    await f();
    onChanged();
  });
  // Turning sync on for a copy that is behind, and removing one, each ask first.
  const [asking, setAsking] = useState<"sync" | "remove" | null>(null);
  const id = copy.id;
  const synced = copy.sync === "auto";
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
      <div className="share-sync">
        <span>
          Keep in sync
          <small>New versions go to the copy on their own.</small>
        </span>
        <Switch on={synced} label={`Keep the copy ${words.where} in sync`} onToggle={toggleSync} disabled={act.busy} />
      </div>
      {asking ? (
        <div className="share-ask" role="group" aria-label={asking === "sync" ? "Keep in sync" : "Remove copy"}>
          <p>{asking === "sync" ? `Keep in sync will update this copy to version ${copy.version + copy.behind}.` : words.removeAsk}</p>
          <div className="share-acts">
            <Button variant={asking === "sync" ? "link" : "link-danger"} disabled={act.busy} onClick={confirm}>
              {asking === "sync" ? "Turn on" : "Remove copy"}
            </Button>
            <Button variant="link" onClick={() => setAsking(null)}>
              Cancel
            </Button>
          </div>
        </div>
      ) : (
        <div className="share-acts">
          {copy.behind > 0 && (
            <Button variant="link" disabled={act.busy} onClick={() => void act.run(() => client.call("copy-update", { params: { id } }))}>
              Update copy
            </Button>
          )}
          <Button variant="link-danger" disabled={act.busy} onClick={() => setAsking("remove")}>
            Remove copy
          </Button>
        </div>
      )}
      <ErrorText error={act.error} />
    </>
  );
}
