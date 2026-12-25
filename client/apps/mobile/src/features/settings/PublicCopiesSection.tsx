import { useCallback, useEffect, useState } from "react";
import { View } from "react-native";
import { agentPublishing, agentPublishWords, isHostedAddress, removeHostAsk, serverHas } from "@cadenza/app-state";
import type { ShareHost } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { Switch } from "../../ui/Switch";
import { ConnectAddress } from "../sharing/ConnectAddress";
import { ConnectSteps } from "../sharing/ConnectSteps";
import { HOSTED_WEB_URL, useConnect } from "../sharing/useConnect";
import { AgentLinks } from "./AgentLinks";
import { HostCopies } from "./HostCopies";

/** Settings → Sharing: the sources you publish copies to (each can be renamed), and connecting another by a code confirmed on it. */
export function PublicCopiesSection({
  title,
  source,
  publicMode,
  hosted = true,
  pollMs = 2000,
}: {
  title: string;
  /** This source, by its name. */
  source: string;
  publicMode?: boolean;
  hosted?: boolean;
  pollMs?: number;
}) {
  const { client, sourceId } = useApp();
  const { toast } = useShell();
  const [sync, setSync] = useSyncNewCopies(sourceId);
  const [hosts, setHosts] = useState<ShareHost[]>();
  /** Agents publish whatever they can open, not only their own work. */
  const [anything, setAnything] = useState(false);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<ShareHost>();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [removing, setRemoving] = useState<ShareHost | null>(null);
  const ask = removing ? removeHostAsk(removing.name, removing.copies.length, source) : null;

  const load = useCallback(() => {
    void agentPublishing(client);
    client.call("share-hosts").then(
      (r) => setHosts(r?.hosts ?? []),
      () => undefined,
    );
  }, [client]);
  useEffect(load, [load]);
  useEffect(() => void serverHas(client, "agent-publishing").then(setAnything), [client]);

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

  const onConnected = useCallback(() => {
    toast("Connected. Share now offers it");
    load();
  }, [toast, load]);
  const {
    conn,
    hosted: toHosted,
    start,
    busy: starting,
    error: connectError,
    failed,
    ended,
    checkAgain,
    reset,
  } = useConnect(onConnected, pollMs);
  // Cadenza Hosted never offers to connect to itself.
  const onHosted = isHostedAddress(useApp().serverUrl);
  return (
    <View>
      <SectionLabel>{title}</SectionLabel>
      <CellGroup>
        <Cell
          title="Keep new public copies up to date"
          sub="Off: a copy changes only when you press Update. You can change it for each artifact in Share."
          right={<Switch value={sync} onChange={setSync} label="Keep new public copies up to date" testID="sync-new-copies" />}
        />
      </CellGroup>
      <Note>
        A public copy is frozen and lives on the source you publish it to{publicMode ? "" : `, so ${source} stays private`}. Deleting
        something here never deletes its copy there.
      </Note>
      <SectionLabel sub>{`${source} publishes to`}</SectionLabel>
      <CellGroup testID="share-hosts">
        {hosts?.map((h) => (
          <View key={h.id}>
            <Cell
              icon="globe"
              title={h.name}
              sub={`${new URL(h.url).host} · ${h.copies.length} ${h.copies.length === 1 ? "copy" : "copies"}`}
              right={
                <LinkButton label="Remove" danger disabled={busy} accessibilityLabel={`Remove ${h.name}`} onPress={() => setRemoving(h)} />
              }
            />
            <Cell
              title="Rename"
              chevron
              disabled={busy}
              accessibilityLabel={`Rename ${h.name}`}
              onPress={() => {
                setError("");
                setName(h.name);
                setRenaming(h);
              }}
            />
            <HostCopies host={h} onChanged={load} />
            {h.disconnected ? (
              <Note>{`${h.name} disconnected ${source}, so nothing goes there any more. Connect it again, or remove it here.`}</Note>
            ) : (
              <Cell
                title="Agents may publish here"
                sub={anything ? agentPublishWords.switchHint : agentPublishWords.switchHintOwn}
                right={
                  <Switch
                    value={h.agents_may_publish}
                    disabled={busy}
                    label={`Agents may publish to ${h.name}`}
                    onChange={(on) =>
                      void act(() => client.call("share-host-set", { params: { id: h.id }, body: { agents_may_publish: on } }), "Saved")
                    }
                  />
                }
              />
            )}
          </View>
        ))}
        {hosted && !onHosted ? (
          <Cell
            icon="plus"
            tone="add"
            title="Connect Cadenza Hosted"
            sub="cadenza.mutex.solutions"
            onPress={() => void start(HOSTED_WEB_URL)}
            testID="connect-hosted"
          />
        ) : null}
        <Cell icon="plus" tone="add" title="Connect another source" onPress={() => setAdding(true)} testID="add-share-host" />
      </CellGroup>
      {anything ? <AgentLinks hosts={hosts} onChanged={load} /> : null}
      {(error || connectError) && !adding && !conn && !renaming ? <Note tone="error">{error || connectError}</Note> : null}
      <Sheet visible={!!renaming} title="Rename" onClose={() => setRenaming(undefined)} testID="rename-host-sheet">
        <Field label="Name" value={name} onChangeText={setName} autoCorrect={false} maxLength={80} testID="host-name" />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title="Save"
          kind="primary"
          busy={busy}
          disabled={!name.trim() || name.trim() === renaming?.name}
          onPress={() =>
            renaming &&
            void act(() => client.call("share-host-set", { params: { id: renaming.id }, body: { name: name.trim() } }), "Renamed").then(
              (ok) => ok && setRenaming(undefined),
            )
          }
          testID="host-name-save"
        />
      </Sheet>
      <ConfirmSheet
        visible={removing !== null}
        title={ask?.title ?? ""}
        message={ask?.message ?? ""}
        confirmLabel="Remove"
        cancelLabel="Keep it"
        danger
        busy={busy}
        error={removing ? error : ""}
        onConfirm={() => {
          const h = removing;
          if (!h) return;
          void act(() => client.call("share-host-remove", { params: { id: h.id } }), `Removed ${h.name}. Its copies stay there`).then(
            (ok) => ok && setRemoving(null),
          );
        }}
        onCancel={() => setRemoving(null)}
      />
      <Sheet visible={adding} title="Connect a source" onClose={() => setAdding(false)} testID="add-host-sheet">
        <Note>A Public source, like your company&apos;s. You&apos;ll confirm a code on it; there&apos;s no key to copy.</Note>
        <ConnectAddress busy={starting} error={connectError} onStart={(to) => void start(to).then((ok) => ok && setAdding(false))} />
      </Sheet>
      <Sheet visible={!!conn} title="Confirm on the source" onClose={reset} testID="connect-sheet">
        {conn && !ended ? <ConnectSteps conn={conn} hosted={toHosted} failed={failed} onCheck={checkAgain} /> : null}
        {conn && connectError ? <Note tone="error">{connectError}</Note> : null}
        {ended ? <Button title="Start again" onPress={reset} testID="connect-again" /> : null}
      </Sheet>
    </View>
  );
}
