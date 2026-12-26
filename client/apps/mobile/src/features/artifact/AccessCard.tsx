import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agoText, decisionMessage, editWords, repoName, sessionName, wantsEdit, type Decision } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { AccessRequest, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { CardButton } from "./CardButton";
import { FollowingLines, useFollowing } from "./FollowingLines";
import { req as reqStyle } from "./requestCard";

const DONE: Record<Exclude<Decision, "allow" | "allow-edit">, string> = {
  "allow-session": "Allowed for this session",
  deny: "Not allowed",
  "deny-mute-session": "Not allowed, session muted",
  "deny-mute-machine": "Not allowed, machine muted",
};

/** An agent asks to read or edit this artifact, with its own unverified reason. */
export function AccessCard(props: { received?: boolean; req: AccessRequest; session?: Session; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [mute, setMute] = useState(false);
  const [error, setError] = useState("");
  const opening = useOpeningTap(mute);
  const { req, session } = props;
  const names = { machines: [], sessions: session ? [session] : [] };
  const agent = sessionName(names, req.session_id);
  const edit = wantsEdit(req);
  const following = useFollowing(edit ? req.artifact_id : undefined);
  const machine = session?.machine ?? req.machine_id;

  function done(decision: Decision): string {
    if (decision === "allow") return `Allowed on ${machine}`;
    if (decision === "allow-edit" || (edit && decision === "allow-session")) return decisionMessage(decision, req, names);
    return DONE[decision];
  }

  async function decide(decision: Decision) {
    setBusy(true);
    setError("");
    try {
      await client.call("access-request-decide", { params: { id: req.id }, body: { decision } });
      // As on the web, only allowing has Undo: undoing a mute's answer would leave the mute.
      toast(done(decision), decision.startsWith("allow") ? () => void reopen() : undefined);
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
    <View {...opening} testID="access-card" style={[reqStyle.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[styles.head, { color: colors.accentInk }]}>
        {edit ? "Edit request" : "Access request"} <Text style={{ color: colors.mutedOnFill }}>· {agoText(req.created_at)}</Text>
      </Text>
      <Text style={[reqStyle.body, { color: colors.text }]}>
        <Text style={{ fontWeight: "700" }}>{agent}</Text> on {machine} wants to {edit ? "edit" : "read"} this
      </Text>
      {session?.repo ? <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{repoName(session.repo)}</Text> : null}
      {edit ? null : <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{S.artifact.readRequest}</Text>}
      {req.reason ? (
        <View style={[styles.why, { borderLeftColor: colors.lineStrong }]}>
          <Text style={[reqStyle.body, { color: colors.text }]}>“{req.reason}”</Text>
          <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>
            The agent&apos;s own words, not checked. Make sure they fit what you asked it to do.
          </Text>
        </View>
      ) : null}
      {edit ? (
        <>
          <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{editWords.gives}</Text>
          <FollowingLines lines={following} style={[reqStyle.small, { color: colors.text2 }]} />
        </>
      ) : null}
      {error ? <LiveText style={[reqStyle.small, { color: colors.danger }]}>{error}</LiveText> : null}
      {mute ? (
        <View style={reqStyle.actions}>
          <CardButton grow label="Mute this session" onPress={() => decide("deny-mute-session")} busy={busy} />
          <CardButton grow label={`Mute ${machine}`} onPress={() => decide("deny-mute-machine")} busy={busy} />
        </View>
      ) : edit ? (
        <>
          <View style={reqStyle.actions}>
            <CardButton grow testID="deny" label={editWords.deny} onPress={() => decide("deny")} disabled={busy} />
            <CardButton grow testID="view-only" label={editWords.viewOnly} onPress={() => decide("allow-session")} disabled={busy} />
            <CardButton
              grow
              testID="allow-edit"
              label={editWords.allow}
              primary
              onPress={() => decide("allow-edit")}
              busy={busy}
              disabled={!following}
            />
          </View>
          <View style={styles.more}>{link("Don't allow and mute", () => setMute(true))}</View>
        </>
      ) : (
        <>
          {!props.received && <AlsoLinks about="request" client={client} />}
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
