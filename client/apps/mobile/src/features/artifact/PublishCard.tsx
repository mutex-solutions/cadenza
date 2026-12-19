import { useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { agentLabel, timeAgo } from "@cadenza/app-state";
import type { PublishRequest, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { CardButton } from "./CardButton";

/**
 * Where an agent wants to publish or send this (MP-7): a share host, or a
 * person.
 * @internal Exported for its tests.
 */
export function publishWhere(r: PublishRequest): string {
  if (r.dest === "person" || (r.to && !r.host)) return `send this to ${r.to ?? "a person"}`;
  return `publish this to ${r.host || "a share host"}`;
}

/**
 * An agent asks to publish one of your artifacts to a share host, or send it
 * to a person (the mock's `pubReqHTML`, MP-7): who, where, what that means,
 * Don't allow and Allow publishing.
 */
export function PublishCard(props: { req: PublishRequest; session?: Session; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { req, session } = props;
  const agent = session ? agentLabel(session.agent) : agentLabel(req.agent) || "An agent";
  const machine = session?.machine ?? req.machine_id;
  const person = req.dest === "person" || (!!req.to && !req.host);

  async function decide(decision: "allow" | "deny") {
    setBusy(true);
    setError("");
    try {
      await client.call("publish-request-decide", { params: { id: req.id }, body: { decision } });
      toast(decision === "allow" ? (person ? "Sent" : `Public on ${req.host ?? "the share host"}`) : "Not allowed");
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View testID="publish-card" style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={styles.whoRow}>
        <Icon name="globe" size={15} color={colors.accentInk} />
        <Text style={[styles.head, { color: colors.accentInk }]}>{person ? "Send request" : "Publish request"}</Text>
        <Text style={[styles.small, { color: colors.muted }]}>{timeAgo(req.created_at)} ago</Text>
      </View>
      <Text style={[styles.body, { color: colors.text }]}>
        <Text style={{ fontWeight: "700" }}>{agent}</Text> on {machine} wants to {publishWhere(req)}
      </Text>
      {session?.repo ? (
        <Text style={[styles.small, { color: colors.muted }]}>
          session {session.id.slice(0, 4)} · {session.repo}
        </Text>
      ) : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        {person
          ? "They get a read-only copy of this version."
          : "Anyone with the link could read it. A public copy can't be taken back from people who already saw it."}
      </Text>
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
      <View style={styles.actions}>
        <CardButton testID="publish-deny" label="Don't allow" onPress={() => void decide("deny")} disabled={busy} />
        <View style={styles.fill}>
          <CardButton
            testID="publish-allow"
            label={person ? "Allow sending" : "Allow publishing"}
            primary
            onPress={() => void decide("allow")}
            busy={busy}
          />
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 16,
    gap: 8,
    marginHorizontal: 16,
    marginTop: 22,
  },
  whoRow: { flexDirection: "row", alignItems: "center", gap: 6 },
  head: { fontFamily: MONO, fontSize: 13, fontWeight: "600", flex: 1 },
  body: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  small: { fontFamily: MONO, fontSize: 12 },
  actions: { flexDirection: "row", gap: 10, marginTop: 4 },
  fill: { flex: 1 },
});
