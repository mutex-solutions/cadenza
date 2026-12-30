import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import {
  NO_TOLD_AFTER_MS,
  agentLabel,
  agentReasonNote,
  agoText,
  publishAnswerLine,
  publishDecision,
  publishPages,
  publishScope,
  repoName,
  serverHas,
  undoneLateLine,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { PublishRequest, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { SeenAs } from "../names/SeenAs";
import { sendAs, useNameLine, useNameLineState } from "../names/useNameLine";
import { CardButton } from "./CardButton";
import { cardStyles } from "./cardStyles";
import { req as reqStyle } from "./requestCard";
import { useSettled } from "./useSettled";
import { LiveText } from "../../ui/spoken";
import { useVeryLargeText } from "../../ui/useLargeText";

/**
 * Where an agent wants to publish or send this: a share host, or a person.
 * @internal Exported for its tests.
 */
export function publishWhere(r: PublishRequest): string {
  if (r.dest === "person" || (r.to && !r.host)) return `send this to ${r.to ?? "a person"}`;
  return `publish this to ${r.host || "a public server"}`;
}

/**
 * An agent asks to publish one of your artifacts to a share host, or send it to a person, with its own unverified reason.
 * Allow sends the version the card names.
 */
export function PublishCard(props: { req: PublishRequest; session?: Session; above?: number; onDone: () => void }) {
  const { colors } = useTheme();
  const large = useVeryLargeText();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { req, session } = props;
  const agent = session ? agentLabel(session.agent) : agentLabel(req.agent) || "An agent";
  const machine = session?.machine ?? req.machine_id;
  const person = req.dest === "person" || (!!req.to && !req.host);
  const line = useNameLine(client, req.host_id, !person);
  const name = useNameLineState(line);
  // The line moves the buttons when it comes or says something else, too.
  const settled = useSettled(
    JSON.stringify([req.id, req.version, props.above, name?.name, name?.open, name?.look, name?.error, name?.names]),
  );

  async function decide(decision: "allow" | "deny") {
    setBusy(true);
    setError("");
    const pressed = Date.now();
    try {
      const answer = (as: { as?: string }) =>
        client.call("publish-request-decide", { params: { id: req.id }, body: publishDecision(req, decision, as) });
      if (decision === "deny") await answer({});
      else if (!(await sendAs(line, answer))) return;
      // Only a no has Undo: an allowed copy is out already. An older server can't take a no back.
      const undo = decision === "deny" && (await serverHas(client, "undo-deny")) ? () => void reopen(pressed) : undefined;
      toast(publishAnswerLine(req, decision), undo, undo && NO_TOLD_AFTER_MS);
      props.onDone();
    } catch (err) {
      setError(errorText(err));
      // Refused because the work has a newer version: read the request again, to decide about that one.
      if (err instanceof ApiError && err.status === 409) props.onDone();
    } finally {
      setBusy(false);
    }
  }

  // Undo takes the no back and the request waits here again. So late that the agent may have heard the no, it says so.
  async function reopen(pressed: number) {
    try {
      await client.call("publish-request-undo", { params: { id: req.id } });
      const late = undoneLateLine(req, pressed);
      if (late) toast(late);
      props.onDone();
    } catch (err) {
      toast(errorText(err));
    }
  }

  return (
    <View testID="publish-card" style={[reqStyle.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={[styles.whoRow, large && cardStyles.headLarge]}>
        <Icon name={person ? "users" : "globe"} size={15} color={colors.accentInk} />
        <Text style={[styles.head, { color: colors.accentInk }]}>{person ? "Send request" : "Publish request"}</Text>
        <Text style={[reqStyle.small, { color: colors.mutedOnFill }, large && cardStyles.whenLarge]}>{agoText(req.created_at)}</Text>
      </View>
      <Text style={[reqStyle.body, { color: colors.text }]}>
        <Text style={{ fontWeight: "700" }}>{agent}</Text> on {machine} wants to {publishWhere(req)}
      </Text>
      {session?.repo ? (
        <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>
          session {session.id.replace(/^s_/, "").slice(0, 4)} · {repoName(session.repo)}
        </Text>
      ) : null}
      {req.reason ? (
        <View style={[styles.why, { borderLeftColor: colors.lineStrong }]}>
          <Text style={[reqStyle.body, { color: colors.text }]}>“{req.reason}”</Text>
          <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{agentReasonNote}</Text>
        </View>
      ) : null}
      <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{publishScope(req)}</Text>
      {publishPages(req) ? <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>{publishPages(req)}</Text> : null}
      <Text style={[reqStyle.small, { color: colors.mutedOnFill }]}>
        {person
          ? "They get a read-only copy."
          : "Anyone with the link can view it. A public page can't be taken back from people who already saw it."}
      </Text>
      <SeenAs line={line} where="agent" busy={busy} />
      {error ? <LiveText style={[reqStyle.small, { color: colors.danger }]}>{error}</LiveText> : null}
      <View style={reqStyle.actions}>
        <CardButton grow testID="publish-deny" label="Don't allow" onPress={() => void decide("deny")} disabled={busy} />
        <CardButton
          grow
          testID="publish-allow"
          label={person ? "Allow sending" : "Allow publishing"}
          primary
          onPress={() => void decide("allow")}
          disabled={!settled}
          busy={busy}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  whoRow: { flexDirection: "row", alignItems: "center", gap: 6 },
  head: { fontFamily: MONO, fontSize: 13, fontWeight: "600", flex: 1 },
  why: { borderLeftWidth: 2, paddingLeft: 10, gap: 4 },
});
