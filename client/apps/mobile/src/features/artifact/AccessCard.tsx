import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agoText, repoName, sessionName } from "@cadenza/app-state";
import type { AccessRequest, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { CardButton } from "./CardButton";
import { req as reqStyle } from "./requestCard";

/** The answers to an access request (spec permission.go Decision*). */
type Decision = "allow" | "allow-session" | "deny" | "deny-mute-session" | "deny-mute-machine";

const DONE: Record<Exclude<Decision, "allow">, string> = {
  "allow-session": "Allowed for this session",
  deny: "Not allowed",
  "deny-mute-session": "Not allowed, session muted",
  "deny-mute-machine": "Not allowed, machine muted",
};

/** An agent asks to read this artifact, with its own unverified reason. */
export function AccessCard(props: { req: AccessRequest; session?: Session; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [mute, setMute] = useState(false);
  const [error, setError] = useState("");
  const { req, session } = props;
  const agent = sessionName({ machines: [], sessions: session ? [session] : [] }, req.session_id);
  const machine = session?.machine ?? req.machine_id;

  async function decide(decision: Decision) {
    setBusy(true);
    setError("");
    try {
      await client.call("access-request-decide", { params: { id: req.id }, body: { decision } });
      // As on the web, only allowing has Undo: undoing a mute's answer would leave the mute.
      toast(
        decision === "allow" ? `Allowed on ${machine}` : DONE[decision],
        decision.startsWith("allow") ? () => void reopen() : undefined,
      );
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  // Undo takes the permission back and the request waits here again.
  async function reopen() {
    try {
      await client.call("access-request-undo", { params: { id: req.id } });
      props.onDone();
    } catch (err) {
      toast(errorText(err));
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
        Access request <Text style={{ color: colors.muted }}>· {agoText(req.created_at)}</Text>
      </Text>
      <Text style={[reqStyle.body, { color: colors.text }]}>
        <Text style={{ fontWeight: "700" }}>{agent}</Text> on {machine} wants to read this
      </Text>
      {session?.repo ? <Text style={[reqStyle.small, { color: colors.muted }]}>{repoName(session.repo)}</Text> : null}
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
          <CardButton grow label="Mute this session" onPress={() => decide("deny-mute-session")} busy={busy} />
          <CardButton grow label={`Mute ${machine}`} onPress={() => decide("deny-mute-machine")} busy={busy} />
        </View>
      ) : (
        <>
          <AlsoLinks about="request" client={client} />
          <View style={reqStyle.actions}>
            <CardButton grow testID="deny" label="Don't allow" onPress={() => decide("deny")} disabled={busy} />
            <CardButton grow testID="allow" label={`Allow on ${machine}`} primary onPress={() => decide("allow")} busy={busy} />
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
  more: { flexDirection: "row", flexWrap: "wrap", columnGap: 16, justifyContent: "center" },
  link: { minHeight: 44, justifyContent: "center" },
  linkText: { fontFamily: MONO, fontSize: 13 },
});
