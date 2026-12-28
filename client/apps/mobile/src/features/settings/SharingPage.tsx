import { useCallback, useEffect, useState } from "react";
import { agentPublishing, isHostedAddress, removeHostAsk, whenServerSays } from "@cadenza/app-state";
import type { ShareHost } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { SettingSwitch } from "../../ui/SettingChoice";
import { SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { Sheet } from "../../ui/Sheet";
import { ConnectAddress } from "../sharing/ConnectAddress";
import { ConnectSteps } from "../sharing/ConnectSteps";
import { HOSTED_WEB_URL, useConnect } from "../sharing/useConnect";
import { useAgentLinks } from "./useAgentLinks";
import { HostSheet } from "./HostSheet";
import { PeopleRows } from "./PeopleRows";
import { hostFacts, knowFacts } from "./serverFacts";
import { useServerInfo } from "./useServerInfo";

const W = S.phoneSettings;

/** A source's settings → Sharing: where it publishes, what agents publish by themselves, and the people it shares with. */
export function SharingPage({ pollMs = 2000 }: { pollMs?: number }) {
  const { client, sourceId, serverUrl } = useApp();
  const { toast, sources } = useShell();
  const info = useServerInfo();
  const here = sources.conns[sourceId]?.source.name ?? sourceId;
  const [sync, setSync] = useSyncNewCopies(sourceId);
  const [hosts, setHosts] = useState<ShareHost[]>();
  /** Agents publish whatever they can open, and the server lists what they did. */
  const [listed, setListed] = useState(false);
  const [adding, setAdding] = useState(false);
  const [openId, setOpenId] = useState<string>();
  const [removing, setRemoving] = useState<ShareHost>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  /** Why the list can't be read: without it the page would look as if there were none. */
  const [unread, setUnread] = useState("");

  const load = useCallback(() => {
    void agentPublishing(client);
    client.call("share-hosts").then(
      (r) => {
        const now = r?.hosts ?? [];
        setHosts(now);
        setUnread("");
        knowFacts(client, hostFacts(now));
      },
      (e: unknown) => setUnread(errorText(e)),
    );
  }, [client]);
  useEffect(load, [load]);
  useEffect(() => whenServerSays(client, "agent-publishing", setListed), [client]);
  const agentLinks = useAgentLinks(listed, hosts, load);

  async function act(f: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError("");
    try {
      await f();
      toast(done);
      load();
      return true;
    } catch (e) {
      setError(errorText(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  const letAgents = (h: ShareHost, on: boolean) =>
    void act(() => client.call("share-host-set", { params: { id: h.id }, body: { agents_may_publish: on } }), "Saved");

  const onConnected = useCallback(() => {
    toast("Connected. Share now offers it");
    load();
  }, [toast, load]);
  const connect = useConnect(onConnected, pollMs);
  const { conn } = connect;
  const start = (url: string) => void connect.start(url).then((ok) => ok && setAdding(false));

  const [first] = hosts ?? [];
  const only = hosts?.length === 1 && first && !first.disconnected ? first : undefined;
  const open = hosts?.find((h) => h.id === openId);
  const ask = removing && removeHostAsk(removing.name, removing.copies.length, here);
  return (
    <>
      {info?.visible.publicCopies === false ? null : (
        <>
          <CellGroup>
            <SettingSwitch title={W.autoUpdate} value={sync} onChange={setSync} testID="sync-new-copies" />
          </CellGroup>
          <SettingLabel>{W.publicLinks}</SettingLabel>
          <CellGroup testID="share-hosts">
            {hosts?.flatMap((h) => [
              <SettingRow
                key={h.id}
                title={h.name}
                value={W.copies(h.copies.length)}
                chevron
                onPress={() => {
                  setError("");
                  setOpenId(h.id);
                }}
                testID={`host-${h.id}`}
              />,
              h.disconnected ? (
                <FaultRow
                  key={`${h.id}/fault`}
                  who={h.name}
                  words={W.disconnectedYou}
                  fix={{
                    label: W.connect,
                    disabled: connect.busy,
                    onPress: () => start(isHostedAddress(h.url) ? HOSTED_WEB_URL : h.url),
                  }}
                  testID={`host-fault-${h.id}`}
                />
              ) : null,
            ])}
            {only ? (
              <SettingSwitch
                title={W.agentsPublish}
                value={only.agents_may_publish}
                disabled={busy}
                onChange={(on) => letAgents(only, on)}
                testID="agents-publish"
              />
            ) : null}
            {agentLinks}
            <SettingRow
              title={W.addPublishing}
              tone="add"
              onPress={() => {
                setError("");
                setAdding(true);
              }}
              testID="add-share-host"
            />
          </CellGroup>
        </>
      )}
      {unread ? <Note tone="error">{unread}</Note> : null}
      {error && !open && !removing ? <Note tone="error">{error}</Note> : null}
      {connect.error && !adding && !conn ? <Note tone="error">{connect.error}</Note> : null}
      {info?.caps.mode === "public" ? <PeopleRows /> : null}
      <HostSheet
        host={open}
        // Only one: its switch stands on the page.
        onAgents={open && !open.disconnected && open !== only ? (on) => letAgents(open, on) : undefined}
        busy={busy}
        error={error}
        onRename={(h, name) => void act(() => client.call("share-host-set", { params: { id: h.id }, body: { name } }), "Renamed")}
        onRemove={(h) => {
          setOpenId(undefined);
          setRemoving(h);
        }}
        onChanged={load}
        onClose={() => setOpenId(undefined)}
      />
      <ConfirmSheet
        visible={!!removing}
        title={ask?.title ?? ""}
        message={ask?.message ?? ""}
        confirmLabel={W.remove}
        cancelLabel={W.keepIt}
        danger
        busy={busy}
        error={error}
        onConfirm={() =>
          removing &&
          void act(
            () => client.call("share-host-remove", { params: { id: removing.id } }),
            `Removed ${removing.name}. Its copies stay there`,
          ).then((ok) => ok && setRemoving(undefined))
        }
        onCancel={() => setRemoving(undefined)}
      />
      <SettingSheet visible={adding} title={W.addPublishing} onClose={() => setAdding(false)} testID="add-host-sheet">
        {/* Cadenza Hosted never offers to connect to itself. */}
        {info?.caps.hostedOff || isHostedAddress(serverUrl) ? null : (
          <CellGroup>
            <SettingRow
              title="Cadenza Hosted"
              chevron
              disabled={connect.busy}
              onPress={() => start(HOSTED_WEB_URL)}
              testID="connect-hosted"
            />
          </CellGroup>
        )}
        <ConnectAddress busy={connect.busy} error={connect.error} onStart={start} />
      </SettingSheet>
      <Sheet visible={!!conn} title="Confirm on the server" onClose={connect.reset} testID="connect-sheet">
        {conn && !connect.ended ? (
          <ConnectSteps server conn={conn} hosted={connect.hosted} failed={connect.failed} onCheck={connect.checkAgain} />
        ) : null}
        {conn && connect.error ? <Note tone="error">{connect.error}</Note> : null}
        {connect.ended ? <Button title="Start again" onPress={connect.reset} testID="connect-again" /> : null}
      </Sheet>
    </>
  );
}
