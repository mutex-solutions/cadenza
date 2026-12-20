import { useCallback, useEffect, useState, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import * as Clipboard from "expo-clipboard";
import { behindLabel, copyStateLabel, copyWhere, webUrl } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { Switch } from "../../ui/Switch";

/** One destination card of the sheet (the mock's `.dest`): an icon tile, a title and a line under it. */
function Dest(props: { icon: IconName; title: string; sub: string; right?: ReactNode; children?: ReactNode }) {
  const { colors } = useTheme();
  return (
    <View style={[styles.dest, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
      <View style={styles.destH}>
        <View style={[styles.ico, { backgroundColor: colors.surface }]}>
          <Icon name={props.icon} size={18} color={colors.text2} />
        </View>
        <View style={styles.tx}>
          <Text style={[styles.b, { color: colors.text }]}>{props.title}</Text>
          <Text style={[styles.small, { color: colors.muted }]}>{props.sub}</Text>
        </View>
        {props.right}
      </View>
      {props.children}
    </View>
  );
}

/** A link in mono with Copy, as the mock draws it. */
function LinkRow(props: { link: string; label: string }) {
  const { colors } = useTheme();
  const { toast } = useShell();
  return (
    <View style={[styles.link, { backgroundColor: colors.surface, borderColor: colors.line }]}>
      <Text numberOfLines={1} style={[styles.mono, { color: colors.text2 }]}>
        {props.link.replace(/^https?:\/\//, "")}
      </Text>
      <LinkButton
        label="Copy"
        accessibilityLabel={props.label}
        onPress={() => void Clipboard.setStringAsync(props.link).then(() => toast("Link copied"))}
      />
    </View>
  );
}

/**
 * Share (the mock's `shareSheet`, UP-11): send a copy to a person, publish
 * a frozen public copy on a share host, or copy the link on your own server;
 * then each copy you sent, with Update copy, Keep in sync and Remove.
 */
export function ShareSheet(props: { id: string | null; title: string; onClose: () => void }) {
  const { colors } = useTheme();
  const { client, serverUrl } = useApp();
  const { toast } = useShell();
  const [hosts, setHosts] = useState<ShareHost[]>([]);
  const [copies, setCopies] = useState<SentCopy[]>([]);
  const [to, setTo] = useState("");
  const [syncNew] = useSyncNewCopies();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [mode, setMode] = useState<string>();
  const id = props.id;
  useEffect(() => {
    if (!id) return;
    client.call("version").then(
      (v) => setMode(v.mode),
      () => undefined,
    );
  }, [client, id]);

  const load = useCallback(() => {
    if (!id) return;
    Promise.all([client.call("share-hosts"), client.call("artifact-copies", { params: { id } })]).then(
      ([h, c]) => {
        setHosts(h.hosts);
        setCopies(c.copies);
      },
      (e: unknown) => setError(errorText(e)),
    );
  }, [client, id]);
  useEffect(() => {
    setError("");
    setTo("");
    load();
  }, [load]);

  async function act(f: () => Promise<unknown>, done?: string) {
    setBusy(true);
    setError("");
    try {
      await f();
      if (done) toast(done);
      load();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!id) return null;
  const live = copies.filter((c) => c.state !== "removed");
  const publicOn = (h: ShareHost) => live.find((c) => c.audience === "public" && c.host_id === h.id);
  const people = live.filter((c) => c.audience !== "public");
  const own = webUrl({ kind: "artifact", origin: new URL(serverUrl).origin, id });

  return (
    <Sheet visible title="Share" onClose={props.onClose} testID="share-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>Send “{props.title}” to a person, or make a read-only public link.</Text>

      <Dest icon="users" title="Send to a person" sub="They get a read-only copy. Someone new gets a request first.">
        {/* The mock's send row: the address and Send on one line. */}
        <View style={styles.sendRow}>
          <TextInput
            accessibilityLabel="Email or @handle"
            value={to}
            onChangeText={setTo}
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="email-address"
            placeholder="Email or @handle"
            placeholderTextColor={colors.muted}
            style={[styles.to, { color: colors.text, backgroundColor: colors.surface, borderColor: colors.line }]}
            testID="share-to"
          />
          <Button
            title="Send"
            kind="primary"
            disabled={!to.trim() || busy}
            onPress={() =>
              void act(async () => {
                await client.call("copy-send", { params: { id }, body: { to: to.trim() } });
                setTo("");
              }, `Sent to ${to.trim()}`)
            }
            testID="share-send"
          />
        </View>
        {people.map((c) => (
          <CopyLine key={c.id} copy={c} busy={busy} act={act} />
        ))}
      </Dest>

      {hosts
        .filter((h) => h.publishes || publicOn(h))
        .map((h) => {
          const c = publicOn(h);
          if (!c)
            return (
              <Dest
                key={h.id}
                icon="globe"
                title={`Public link on ${h.name}`}
                sub={`The copy is stored on ${h.name} (${hostOf(h.url)}). Your server stays private, and the link works while it's off.`}
              >
                <Button
                  title={`Publish a copy to ${h.name}`}
                  kind="primary"
                  disabled={busy}
                  onPress={() =>
                    void act(
                      () => client.call("copy-publish", { params: { id }, body: { host_id: h.id, sync: syncNew } }),
                      `Published on ${h.name}`,
                    )
                  }
                  testID={`share-publish-${h.id}`}
                />
                <Text style={[styles.small, { color: colors.muted }]}>
                  Anyone with the link can read it. Removing the copy later doesn&apos;t reach people who already saw it.
                </Text>
              </Dest>
            );
          return (
            <Dest key={h.id} icon="globe" title={`Public on ${h.name}`} sub={`${copyStateLabel(c)} · version ${c.version}`}>
              {c.link ? <LinkRow link={c.link} label={`Copy the link on ${h.name}`} /> : null}
              <CopyLine copy={c} busy={busy} act={act} />
            </Dest>
          );
        })}

      {!hosts.some((h) => h.publishes || publicOn(h)) ? (
        <Dest icon="globe" title="Public link" sub="A frozen copy anyone with the link can read.">
          {mode === "public" ? (
            <Button
              title="Make public links on this server"
              kind="primary"
              disabled={busy}
              onPress={() => void act(() => client.call("share-host-here"), "Public links are on")}
              testID="share-here"
            />
          ) : (
            <Text style={[styles.small, { color: colors.muted }]}>
              This server is private. Connect Cadenza Hosted or another Public source in Settings → Public copies to make public links.
            </Text>
          )}
        </Dest>
      ) : null}

      <Dest icon="server" title="Link on your server" sub="Works only where your server is reachable, like at home or on your VPN.">
        <LinkRow link={own} label="Copy the link on your server" />
      </Dest>

      {error ? (
        <Note tone="error" testID="share-error">
          {error}
        </Note>
      ) : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        Never shared: questions, your answers, your comments, machine names. A public link skips agent permissions: anyone with it can read
        the page.
      </Text>
    </Sheet>
  );
}

/** A sent copy's state, with Update copy when behind, Keep in sync and Remove. */
function CopyLine(props: { copy: SentCopy; busy: boolean; act: (f: () => Promise<unknown>, done?: string) => Promise<void> }) {
  const { client } = useApp();
  const c = props.copy;
  const behind = behindLabel(c);
  const synced = c.sync === "auto";
  return (
    <CellGroup>
      <Cell
        title={copyWhere(c)}
        sub={`${behind || "Up to date"}${c.sent_by ? ` · sent by ${c.sent_by}` : ""}`}
        right={
          behind ? (
            <LinkButton
              label="Update copy"
              disabled={props.busy}
              onPress={() => void props.act(() => client.call("copy-update", { params: { id: c.id } }), "Copy updated")}
            />
          ) : undefined
        }
      />
      <Cell
        title="Keep in sync"
        sub={synced ? "New versions go to the copy on their own." : "Off: the copy changes only when you press Update."}
        right={
          <Switch
            value={synced}
            disabled={props.busy}
            label={c.host ? `Keep the copy on ${c.host} in sync` : "Keep the copy in sync"}
            onChange={(on) => void props.act(() => client.call("copy-sync", { params: { id: c.id }, body: { sync: on } }))}
          />
        }
      />
      <Cell
        tone="danger"
        title={c.audience === "public" && c.host ? `Remove copy from ${c.host}` : "Take the copy back"}
        disabled={props.busy}
        onPress={() => void props.act(() => client.call("copy-remove", { params: { id: c.id } }), "Copy removed")}
      />
    </CellGroup>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  dest: { borderWidth: 1, borderRadius: 14, padding: 12, gap: 10 },
  destH: { flexDirection: "row", alignItems: "center", gap: 12 },
  ico: { width: 36, height: 36, borderRadius: 10, alignItems: "center", justifyContent: "center" },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  b: { fontFamily: MONO, fontSize: 15, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  mono: { fontFamily: MONO, fontSize: 13, flex: 1 },
  link: {
    flexDirection: "row",
    alignItems: "center",
    gap: 8,
    borderWidth: 1,
    borderRadius: 10,
    paddingLeft: 12,
    paddingRight: 4,
    minHeight: 44,
  },
  sendRow: { flexDirection: "row", alignItems: "center", gap: 8 },
  to: { flex: 1, height: 46, borderWidth: 1, borderRadius: 12, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
  fill: { flex: 1 },
});

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}
