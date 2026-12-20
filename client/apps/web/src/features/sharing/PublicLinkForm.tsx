/**
 * Share → Public link: choose where the frozen copy lives first, read where
 * that is, then publish. With nowhere to publish yet, it offers the way to
 * get one: public links on this server (Public mode), or connecting Cadenza
 * Hosted or another Public source (Local mode).
 */
import { useEffect, useState, type FormEvent } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { Button, ErrorText, Icon, Select, SwitchRow, useAction } from "@cadenza/ui-web";
import { syncNewCopiesPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ConnectSourceForm } from "./ConnectSourceForm.tsx";

/** Where a copy on this host lives, in one sentence. */
export function whereLine(h: ShareHost): string {
  const host = hostOf(h.url);
  if (h.name === "This server") return `The copy is stored on this server (${host}). Anyone with the link can read it.`;
  return `The copy is stored on ${h.name} (${host}). Anyone with the link can read it; your server stays private.`;
}

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

export function PublicLinkForm({
  id,
  hosts,
  version,
  latest,
  onDone,
}: {
  id: string;
  hosts: ShareHost[];
  /** The round on screen to freeze; omitted means the latest. */
  version?: number;
  /** The number of published versions; Keep in sync only applies to the latest. */
  latest?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const usable = hosts.filter((h) => h.publishes);
  // Hosts load after the first render: until you pick one, it is the first.
  const [picked, setHostId] = useState("");
  const hostId = picked || usable[0]?.id || "";
  const host = usable.find((h) => h.id === hostId);
  const [wantsSync, setWantsSync] = useState(syncNewCopiesPref.get());
  const older = version !== undefined && latest !== undefined && version < latest;
  const sync = wantsSync && !older;
  const publish = useAction(async () => {
    await client.call("copy-publish", { params: { id }, body: { host_id: hostId, sync, version } });
    onDone();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void publish.run();
  };
  const head = (
    <div className="cz-dest-h">
      <span className="ico" aria-hidden="true">
        <Icon name="globe" size={19} />
      </span>
      <span className="tx">
        <b>Public link</b>
        <small>A frozen copy anyone with the link can read. Changes here reach it only when you update it.</small>
      </span>
    </div>
  );
  if (usable.length === 0) {
    return (
      <div className="cz-dest">
        {head}
        <NowhereYet onReady={onDone} />
      </div>
    );
  }
  return (
    <form className="cz-dest" onSubmit={submit}>
      {head}
      {usable.length > 1 && (
        <Select
          label="Where the copy lives"
          value={hostId}
          onChange={setHostId}
          options={usable.map((h) => ({ value: h.id, label: h.name }))}
        />
      )}
      {host && <p className="cz-where">{whereLine(host)}</p>}
      <SwitchRow
        label="Keep in sync"
        hint="New versions go to the copy on their own."
        on={sync}
        disabled={older}
        onToggle={() => setWantsSync(!sync)}
      />
      <button type="submit" className="btn pri block" disabled={publish.busy || !hostId}>
        {host ? `Publish a copy to ${host.name}` : "Publish a copy"}
      </button>
      <ErrorText error={publish.error} />
    </form>
  );
}

/** No place to publish yet: offer this server (Public mode) or connecting a source. */
function NowhereYet({ onReady }: { onReady: () => void }) {
  const { client } = useServices();
  const [mode, setMode] = useState<string>();
  const [hostedOff, setHostedOff] = useState(false);
  useEffect(() => {
    client.call("version").then(
      (v) => {
        setMode(v.mode);
        setHostedOff(v.hosted_off ?? false);
      },
      () => setMode("local"),
    );
  }, [client]);
  const here = useAction(async () => {
    await client.call("share-host-here");
    onReady();
  });
  if (!mode) return null;
  if (mode === "public") {
    return (
      <>
        <p className="cz-where">Public links from this server are stored here, where anyone with the link can read them.</p>
        <Button variant="pri" onClick={() => void here.run()} busy={here.busy}>
          Make public links on this server
        </Button>
        <ErrorText error={here.error} />
      </>
    );
  }
  return (
    <>
      <p className="cz-where">This server is private. Public copies are stored on a Public source you connect, like Cadenza Hosted.</p>
      <ul className="set-cells">
        <ConnectSourceForm onConnected={onReady} hosted={!hostedOff} />
      </ul>
    </>
  );
}
