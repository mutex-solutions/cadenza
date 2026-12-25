import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { HOSTED_LINK_HOST, HOSTED_URL, leavingWords, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { CardButton } from "../artifact/CardButton";
import { ScreenBar } from "../settings/ScreenBar";
import { lostHere } from "./waitingHere";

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

function SourceCard(props: { source: Source; signedIn: boolean; onSignIn: () => void; toast: (t: string) => void }) {
  const { colors } = useTheme();
  const { sources } = useShell();
  const [name, setName] = useState(props.source.name);
  const [confirming, setConfirming] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  /** What waited when the question was asked. */
  const [lost, setLost] = useState("");
  const [changed, setChanged] = useState("");
  const [busy, setBusy] = useState(false);
  const [removeError, setRemoveError] = useState("");
  const opening = useOpeningTap(props.signedIn); // Sign out becomes Sign in
  const s = props.source;
  const keptForWords = !!s.removedElsewhere && !!lost;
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
  /** Counts first: nothing is asked, or deleted, on a number that is not known yet. */
  const ask = async (doing: "Signing out" | "Removing it") => {
    setBusy(true);
    setChanged("");
    setRemoveError("");
    const waits = await lostHere(s.id, doing);
    setBusy(false);
    setLost(waits);
    if (doing === "Removing it") setConfirming(true);
    else if (waits) setSigningOut(true);
    else signOut();
  };
  /** Does it when no more waits than the question said; otherwise the question says so and stays. */
  const confirm = async (doing: "Signing out" | "Removing it", go: () => void) => {
    const waits = await lostHere(s.id, doing);
    if (!waits || waits === lost) return go();
    setLost(waits);
    setChanged(leavingWords.changed);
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
      {s.removedElsewhere ? <Text style={[styles.small, { color: colors.muted }]}>{S.sources.removedElsewhere}</Text> : null}
      <View style={styles.row} {...opening}>
        {props.signedIn ? (
          <CardButton
            testID="source-sign-out"
            label={S.account.signOut}
            accessibilityLabel={`${S.account.signOut} of ${s.name}`}
            disabled={busy}
            onPress={() => void ask("Signing out")}
          />
        ) : (
          <CardButton label={S.account.signIn} accessibilityLabel={`${S.account.signIn} to ${s.name}`} primary onPress={props.onSignIn} />
        )}
        <CardButton
          label={S.sources.remove}
          accessibilityLabel={`${S.sources.remove} ${s.name}`}
          disabled={busy}
          onPress={() => void ask("Removing it")}
        />
      </View>
      <ConfirmSheet
        visible={signingOut}
        title={S.sources.signOutQuestion(s.name)}
        message={`${lost} ${s.removedElsewhere ? S.sources.signOutGoes(s.name) : S.sources.signOutNote(s.name)}`}
        error={changed}
        confirmLabel={leavingWords.confirm}
        cancelLabel={leavingWords.stay}
        danger
        onConfirm={() => void confirm("Signing out", signOut)}
        onCancel={() => setSigningOut(false)}
      />
      <ConfirmSheet
        visible={confirming}
        title={S.sources.removeQuestion(s.name)}
        message={[S.sources.removeNote(s.name, new URL(s.url).host), lost].filter(Boolean).join(" ")}
        confirmLabel={keptForWords ? S.sources.deleteAndRemove : S.sources.remove}
        cancelLabel={keptForWords ? S.sources.stay : S.sources.keepIt}
        error={removeError || changed}
        danger
        busy={busy}
        onConfirm={() => void confirm("Removing it", remove)}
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
