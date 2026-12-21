import { useCallback, useEffect, useState } from "react";
import { Linking, View } from "react-native";
import type { ConnectionStart, ShareHost } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { Switch } from "../../ui/Switch";

/** Settings → Public copies: the share hosts you publish to (each can be renamed), and connecting another by a code confirmed on it. */
const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

export function PublicCopiesSection({ title, hosted = true, pollMs = 2000 }: { title: string; hosted?: boolean; pollMs?: number }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [sync, setSync] = useSyncNewCopies();
  const [hosts, setHosts] = useState<ShareHost[]>([]);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<ShareHost>();
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [conn, setConn] = useState<ConnectionStart>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(() => {
    client.call("share-hosts").then(
      (r) => setHosts(r?.hosts ?? []),
      () => undefined,
    );
  }, [client]);
  useEffect(load, [load]);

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

  async function connect(to: string) {
    setBusy(true);
    setError("");
    try {
      setConn(await client.call("connection-start", { body: { url: to } }));
      setAdding(false);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  // Poll the server until the source's owner confirms, refuses or the code expires.
  useEffect(() => {
    if (conn?.status !== "pending") return;
    const t = setTimeout(() => {
      client.call("connection-status", { params: { id: conn.id } }).then(
        (next) => {
          setConn(next);
          if (next.status === "connected") {
            toast("Connected. Share now offers it");
            load();
          }
        },
        (e: unknown) => setError(errorText(e)),
      );
    }, pollMs);
    return () => clearTimeout(t);
  }, [client, conn, pollMs, load, toast]);
  return (
    <View>
      <SectionLabel>{title}</SectionLabel>
      <CellGroup>
        <Cell
          title="Keep new public copies in sync"
          sub="Off: a copy changes only when you press Update. You can change it for each artifact in Share."
          right={<Switch value={sync} onChange={setSync} label="Keep new public copies in sync" testID="sync-new-copies" />}
        />
      </CellGroup>
      <Note>
        A public copy is frozen and lives on the host you publish it to, so your server stays private. Deleting something here never deletes
        its copy there.
      </Note>
      <SectionLabel>Where public copies go</SectionLabel>
      <CellGroup testID="share-hosts">
        {hosts.map((h) => (
          <View key={h.id}>
            <Cell
              icon="globe"
              title={h.name}
              sub={`${new URL(h.url).host} · ${h.copies.length} ${h.copies.length === 1 ? "copy" : "copies"}`}
              right={
                <LinkButton
                  label="Remove"
                  danger
                  disabled={busy}
                  accessibilityLabel={`Remove ${h.name}`}
                  onPress={() =>
                    void act(() => client.call("share-host-remove", { params: { id: h.id } }), `Removed ${h.name}. Its copies stay there`)
                  }
                />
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
            <Cell
              title="Agents may publish here"
              sub="Agents can publish what they made. Publishing yours always needs your OK first."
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
          </View>
        ))}
        {hosted ? (
          <Cell
            icon="plus"
            tone="add"
            title="Connect Cadenza Hosted"
            sub="cadenza.mutex.solutions"
            onPress={() => void connect(HOSTED_WEB_URL)}
            testID="connect-hosted"
          />
        ) : null}
        <Cell icon="plus" tone="add" title="Connect another source" onPress={() => setAdding(true)} testID="add-share-host" />
      </CellGroup>
      {error && !adding && !conn && !renaming ? <Note tone="error">{error}</Note> : null}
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
      <Sheet visible={adding} title="Connect a source" onClose={() => setAdding(false)} testID="add-host-sheet">
        <Note>A Public Cadenza server, like your company&apos;s. You&apos;ll confirm a code on it; there&apos;s no key to copy.</Note>
        <Field
          label="Address"
          value={url}
          onChangeText={setUrl}
          placeholder="https://cadenza.example.com"
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          testID="host-url"
        />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title="Get a code"
          kind="primary"
          busy={busy}
          disabled={!url.trim()}
          onPress={() => void connect(url.trim())}
          testID="host-add"
        />
      </Sheet>
      <Sheet visible={!!conn} title="Confirm on the source" onClose={() => setConn(undefined)} testID="connect-sheet">
        {conn?.status === "pending" ? (
          <>
            <Note>
              Open the source, signed in to the account that should hold your public copies, and confirm code {conn.code}. It works for 10
              minutes.
            </Note>
            <Button
              title="Open the source to confirm"
              kind="primary"
              onPress={() => void Linking.openURL(conn.confirm_url)}
              testID="connect-open"
            />
          </>
        ) : null}
        {conn?.status === "connected" ? <Note>Connected. Public copies can now go there.</Note> : null}
        {conn?.status === "denied" ? <Note tone="error">The source refused the connection.</Note> : null}
        {conn?.status === "expired" ? <Note tone="error">The code expired before it was confirmed. Try again.</Note> : null}
      </Sheet>
    </View>
  );
}
