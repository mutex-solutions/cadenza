import { useCallback, useEffect, useState } from "react";
import { View } from "react-native";
import type { ShareHost } from "@cadenza/app-transport/api";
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

/**
 * Settings → Public copies (the mock's section): Keep new public copies in
 * sync, and the share hosts you publish to, each with whether agents may
 * publish there, its copies, and Remove; Add a share host.
 */
export function PublicCopiesSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [sync, setSync] = useSyncNewCopies();
  const [hosts, setHosts] = useState<ShareHost[]>([]);
  const [adding, setAdding] = useState(false);
  const [form, setForm] = useState({ name: "", url: "", key: "" });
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

  const ok = form.name.trim() && /^https?:\/\/[\w-]+(\.[\w-]+)+/.test(form.url.trim()) && form.key.trim();
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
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
      <SectionLabel>Share hosts</SectionLabel>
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
        <Cell icon="plus" tone="add" title="Add a share host" onPress={() => setAdding(true)} testID="add-share-host" />
      </CellGroup>
      {error && !adding ? <Note tone="error">{error}</Note> : null}
      <Sheet visible={adding} title="Add a share host" onClose={() => setAdding(false)} testID="add-host-sheet">
        <Note>
          Another Cadenza server that is public, like your company&apos;s. Make a host key on it (Settings → Host keys), then paste it here.
        </Note>
        <Field label="Name" value={form.name} onChangeText={(name) => setForm((f) => ({ ...f, name }))} testID="host-name" />
        <Field
          label="Address"
          value={form.url}
          onChangeText={(url) => setForm((f) => ({ ...f, url }))}
          placeholder="https://cadenza.example.com"
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          testID="host-url"
        />
        <Field
          label="Host key"
          value={form.key}
          onChangeText={(key) => setForm((f) => ({ ...f, key }))}
          autoCapitalize="none"
          autoCorrect={false}
          secureTextEntry
          testID="host-key"
        />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title="Add"
          kind="primary"
          busy={busy}
          disabled={!ok}
          onPress={() =>
            void act(
              () => client.call("share-host-add", { body: { name: form.name.trim(), url: form.url.trim(), key: form.key.trim() } }),
              `Added ${form.name.trim()}. Share now offers it`,
            ).then((done) => {
              if (done) {
                setAdding(false);
                setForm({ name: "", url: "", key: "" });
              }
            })
          }
          testID="host-add"
        />
      </Sheet>
    </View>
  );
}
