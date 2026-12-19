import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agentLabel, repoName, timeAgo } from "@cadenza/app-state";
import type { AccessRequest, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { CardButton } from "./CardButton";
import { req as reqStyle } from "./requestCard";

/** The answers to an access request (spec permission.go Decision*). */
type Decision = "allow" | "allow-session" | "deny" | "deny-mute-session" | "deny-mute-machine";

const DONE: Record<Decision, string> = {
  allow: "Allowed on the machine",
  "allow-session": "Allowed for this session",
  deny: "Not allowed",
  "deny-mute-session": "Not allowed, session muted",
  "deny-mute-machine": "Not allowed, machine muted",
};

/**
 * An agent asks to read this artifact (plan §5.7, R11–R12): who, where, its
 * own unverified reason, Allow on the machine, Only this session, Don't
 * allow, or Don't allow and mute.
 */
export function AccessCard(props: { req: AccessRequest; session?: Session; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [mute, setMute] = useState(false);
  const [error, setError] = useState("");
  const { req, session } = props;
  const agent = session ? agentLabel(session.agent) : "An agent";
  const machine = session?.machine ?? req.machine_id;

  async function decide(decision: Decision) {
    setBusy(true);
    setError("");
    try {
      await client.call("access-request-decide", { params: { id: req.id }, body: { decision } });
      toast(DONE[decision]);
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const link = (label: string, onPress: () => void) => (
    <Pressable accessibilityRole="button" onPress={onPress} disabled={busy} style={styles.link}>
      <Text style={[styles.linkText, { color: colors.accentInk }]}>{label}</Text>
    </Pressable>
  );
  return (
    <View testID="access-card" style={[reqStyle.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[styles.head, { color: colors.accentInk }]}>
        Access request <Text style={{ color: colors.muted }}>· {timeAgo(req.created_at)}</Text>
      </Text>
      <Text style={[reqStyle.body, { color: colors.text }]}>
        <Text style={{ fontWeight: "700" }}>{agent}</Text> on {machine} wants to read this
      </Text>
      {session?.repo ? (
        <Text style={[reqStyle.small, { color: colors.muted }]}>
          session {session.id.replace(/^s_/, "").slice(0, 4)} · {repoName(session.repo)}
        </Text>
      ) : null}
      <Text style={[reqStyle.small, { color: colors.muted }]}>It can&apos;t see the name or contents until you allow.</Text>
      {req.reason ? (
        <View style={[styles.why, { borderLeftColor: colors.lineStrong }]}>
          <Text style={[reqStyle.body, { color: colors.text }]}>“{req.reason}”</Text>
          <Text style={[reqStyle.small, { color: colors.muted }]}>
            The agent&apos;s own words, not checked. Make sure they fit what you asked it to do.
          </Text>
        </View>
      ) : null}
      {error ? <Text style={[reqStyle.small, { color: colors.danger }]}>{error}</Text> : null}
      {mute ? (
        <View style={reqStyle.actions}>
          <CardButton label="Mute this session" onPress={() => decide("deny-mute-session")} busy={busy} />
          <CardButton label={`Mute ${machine}`} onPress={() => decide("deny-mute-machine")} busy={busy} />
        </View>
      ) : (
        <>
          <View style={reqStyle.actions}>
            <CardButton testID="deny" label="Don't allow" onPress={() => decide("deny")} disabled={busy} />
            <CardButton testID="allow" label={`Allow on ${machine}`} primary onPress={() => decide("allow")} busy={busy} />
          </View>
          <View style={styles.more}>
            {link("Only this session", () => void decide("allow-session"))}
            {link("Don't allow and mute", () => setMute(true))}
          </View>
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  head: { fontFamily: MONO, fontSize: 13, fontWeight: "700" },
  why: { borderLeftWidth: 2, paddingLeft: 10, gap: 4 },
  more: { flexDirection: "row", gap: 16, justifyContent: "center" },
  link: { minHeight: 44, justifyContent: "center" },
  linkText: { fontFamily: MONO, fontSize: 13 },
});
