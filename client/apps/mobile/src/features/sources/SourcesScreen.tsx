import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { countWaiting, HOSTED_LINK_HOST, HOSTED_URL, leavingWords, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { useWaitingNotes } from "../note/useWaitingNotes";
import { errorText } from "../../context";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { unsent } from "../../lib/unsent";
import { MONO, useTheme } from "../../theme";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { CardButton } from "../artifact/CardButton";
import { unsavedCanvases } from "../canvas/unsavedCanvases";
import { ScreenBar } from "../settings/ScreenBar";

/** Settings → Sources: sign in or out of each, rename it (names are per device), or remove it from this phone. */
export function SourcesScreen(props: { onAdd: (url?: string) => void }) {
  const { colors } = useTheme();
  const { sources, nav, toast } = useShell();
  const list = sources.list ?? [];
  const hasHosted = list.some((s) => s.id === HOSTED_LINK_HOST);
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title={S.sources.title} onBack={() => nav({ type: "pop" })} />
      <ScrollView contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        {list.map((s) => (
          <SourceCard key={s.id} source={s} signedIn={!!sources.conns[s.id]?.signedIn} onSignIn={() => props.onAdd(s.url)} toast={toast} />
        ))}
        <View style={styles.row}>
          <CardButton label={S.sources.add} primary onPress={() => props.onAdd()} />
          {!hasHosted && !sources.hostedOffBy ? <CardButton label={HOSTED_LINK_HOST} onPress={() => props.onAdd(HOSTED_URL)} /> : null}
        </View>
        {!hasHosted && sources.hostedOffBy ? (
          <Text style={[styles.small, { color: colors.muted }]}>{S.onboarding.hostedOff(sources.hostedOffBy.name)}</Text>
        ) : null}
      </ScrollView>
    </View>
  );
}

/** What leaving a source deletes from this phone, in words; empty when nothing waits. notes: those it has not got. */
const lostHere = (doing: "Signing out" | "Removing it", id: string, notes: number) =>
  leavingWords.lost(countWaiting(unsent.all(id), unsavedCanvases.count(id) + notes), doing, "phone");

function SourceCard(props: { source: Source; signedIn: boolean; onSignIn: () => void; toast: (t: string) => void }) {
  const { colors } = useTheme();
  const { sources } = useShell();
  const [name, setName] = useState(props.source.name);
  const [confirming, setConfirming] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  /** What waited when the question was asked. */
  const [lost, setLost] = useState("");
  const waitingNotes = useWaitingNotes(props.source.id);
  const [busy, setBusy] = useState(false);
  const [removeError, setRemoveError] = useState("");
  const opening = useOpeningTap(props.signedIn); // Sign out becomes Sign in
  const s = props.source;
  const signOut = () => {
    setSigningOut(false);
    setBusy(true);
    void sources
      .signOut(s.id)
      .then(
        () => props.toast("Signed out"),
        (e: unknown) => props.toast(errorText(e)),
      )
      .finally(() => setBusy(false));
  };
  const askSignOut = () => {
    const waits = lostHere("Signing out", s.id, waitingNotes);
    setLost(waits);
    if (waits) setSigningOut(true);
    else signOut();
  };
  const remove = () => {
    setBusy(true);
    setRemoveError("");
    void sources
      .remove(s.id)
      .then(
        () => {
          setConfirming(false);
          props.toast(S.sources.removed);
        },
        (e: unknown) => setRemoveError(errorText(e)),
      )
      .finally(() => setBusy(false));
  };
  return (
    <View style={[styles.card, { borderColor: colors.line, backgroundColor: colors.sheet }]}>
      <TextInput
        value={name}
        onChangeText={setName}
        onEndEditing={() => name.trim() !== s.name && void sources.rename(s.id, name)}
        accessibilityLabel={`Name of ${new URL(s.url).host}`}
        style={[styles.name, { color: colors.text }]}
      />
      <Text style={[styles.small, { color: colors.muted }]}>
        {new URL(s.url).host} · {props.signedIn ? S.account.signedIn : S.account.signedOut}
      </Text>
      <View style={styles.row} {...opening}>
        {props.signedIn ? (
          <CardButton
            testID="source-sign-out"
            label={S.account.signOut}
            accessibilityLabel={`${S.account.signOut} of ${s.name}`}
            disabled={busy}
            onPress={askSignOut}
          />
        ) : (
          <CardButton label={S.account.signIn} accessibilityLabel={`${S.account.signIn} to ${s.name}`} primary onPress={props.onSignIn} />
        )}
        <CardButton
          label={S.sources.remove}
          accessibilityLabel={`${S.sources.remove} ${s.name}`}
          disabled={busy}
          onPress={() => {
            setRemoveError("");
            setLost(lostHere("Removing it", s.id, waitingNotes));
            setConfirming(true);
          }}
        />
      </View>
      <ConfirmSheet
        visible={signingOut}
        title={S.sources.signOutQuestion(s.name)}
        message={`${lost} ${S.sources.signOutNote(s.name)}`}
        confirmLabel={leavingWords.confirm}
        cancelLabel={leavingWords.stay}
        danger
        onConfirm={signOut}
        onCancel={() => setSigningOut(false)}
      />
      <ConfirmSheet
        visible={confirming}
        title={S.sources.removeQuestion(s.name)}
        message={[S.sources.removeNote(s.name, new URL(s.url).host), lost].filter(Boolean).join(" ")}
        confirmLabel={S.sources.remove}
        cancelLabel={S.sources.keepIt}
        error={removeError}
        danger
        busy={busy}
        onConfirm={remove}
        onCancel={() => {
          setConfirming(false);
          setRemoveError("");
        }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: 14, gap: 10, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  card: { borderWidth: 1, borderRadius: 6, padding: 12, gap: 6 },
  name: { fontFamily: MONO, fontSize: 16, fontWeight: "700", padding: 0 },
  small: { fontFamily: MONO, fontSize: 12 },
  row: { flexDirection: "row", gap: 8, flexWrap: "wrap" },
});
