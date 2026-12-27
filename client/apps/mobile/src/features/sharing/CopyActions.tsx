/** What you can do to a copy you sent: keep it up to date, update it when it is behind, take it down; or try one again that was not confirmed. */
import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { copyWaitLine, shareAgain, syncHint, type CopyWords } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Switch } from "../../ui/Switch";
import { Text } from "../../ui/Text";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { SeenAs } from "../names/SeenAs";
import { sendAs, useNameLine } from "../names/useNameLine";
import { useAct } from "./useAct";

export function CopyActions({ copy, words, onChanged }: { copy: SentCopy; words: CopyWords; onChanged: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const act = useAct(onChanged);
  // Removing a copy, and turning Keep up to date on for one that is behind, each ask first.
  const [asking, setAsking] = useState<"sync" | "remove">();
  const opening = useOpeningTap(asking);
  // Only a confirmed copy on a connected source takes changes.
  const changes = !words.disconnected && !words.unconfirmed;
  // Sharing a person's copy again goes out under your @name, as the first time did.
  const again = !!words.unconfirmed && !words.disconnected;
  const line = useNameLine(client, copy.host_id, !again || copy.audience === "public");
  const params = { id: copy.id };
  const hint = syncHint(copy, "New versions go to the copy on their own.");
  const newest = copy.version + copy.behind;
  // A canvas's copy takes new text ten quiet minutes after the last change.
  const waits = copy.sync === "auto" && copyWaitLine(copy).updateNow;
  const remove = copy.audience === "public" ? "Unpublish" : "Take back";
  const sync = (on: boolean) => void act.run(() => client.call("copy-sync", { params, body: { sync: on } }));
  const answer = (yes: boolean) => {
    setAsking(undefined);
    if (!yes) return;
    if (asking === "sync") sync(true);
    else void act.run(() => client.call("copy-remove", { params }));
  };
  return (
    <>
      {!changes || copy.audience === "link" ? null : (
        <Switch
          value={copy.sync === "auto"}
          disabled={act.busy}
          label={`Keep the copy ${words.where} up to date, ${hint}`}
          onChange={(on) => (on && copy.behind > 0 ? setAsking("sync") : sync(on))}
        >
          <View style={styles.tx}>
            <Text style={[styles.name, { color: colors.text }]}>Keep up to date</Text>
            <Text style={[styles.small, { color: colors.muted }]}>{waits ? "Updates 10 min after the last change." : hint}</Text>
          </View>
        </Switch>
      )}
      {again ? <SeenAs line={line} where="send" busy={act.busy} /> : null}
      {asking ? (
        <View {...opening}>
          <Text style={[styles.small, { color: colors.text2 }]}>
            {asking === "sync" ? `Keep up to date will update this copy to version ${newest}.` : words.removeAsk}
          </Text>
          <View style={styles.acts}>
            {asking === "sync" ? (
              <LinkButton label="Turn on" onPress={() => answer(true)} />
            ) : (
              <LinkButton label={remove} danger testID="copy-remove-yes" onPress={() => answer(true)} />
            )}
            <LinkButton label="Cancel" onPress={() => answer(false)} />
          </View>
        </View>
      ) : (
        <View {...opening} style={styles.acts}>
          {again ? (
            <LinkButton
              label="Try again"
              disabled={act.busy}
              accessibilityLabel={`Try again: the copy ${words.where}`}
              onPress={() => void act.run(() => sendAs(line, (as) => shareAgain(client, copy, as)))}
            />
          ) : null}
          {(waits || copy.behind > 0) && changes ? (
            <LinkButton
              label={waits ? "Update now" : `Update to version ${newest}`}
              disabled={act.busy}
              onPress={() => void act.run(() => client.call("copy-update", { params }))}
            />
          ) : null}
          <LinkButton
            label={remove}
            danger
            disabled={act.busy}
            accessibilityLabel={`${remove}: the copy ${words.where}`}
            onPress={() => setAsking("remove")}
          />
        </View>
      )}
      {act.error ? <Note tone="error">{act.error}</Note> : null}
    </>
  );
}

const styles = StyleSheet.create({
  tx: { flex: 1, minWidth: 0, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14, lineHeight: 20, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  acts: { flexDirection: "row", alignItems: "center", gap: 20, marginVertical: -6 },
});
