import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { HOSTED_LINK_HOST, HOSTED_URL, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { CardButton } from "../artifact/CardButton";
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

function SourceCard(props: { source: Source; signedIn: boolean; onSignIn: () => void; toast: (t: string) => void }) {
  const { colors } = useTheme();
  const { sources } = useShell();
  const [name, setName] = useState(props.source.name);
  const [confirming, setConfirming] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const [busy, setBusy] = useState(false);
  const [removeError, setRemoveError] = useState("");
  const s = props.source;
  const act = (f: () => Promise<void>, done: string) => () =>
    void f().then(
      () => props.toast(done),
      (e: unknown) => props.toast(errorText(e)),
    );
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
      <View style={styles.row}>
        {props.signedIn ? (
          <CardButton
            testID="source-sign-out"
            label={S.account.signOut}
            accessibilityLabel={`${S.account.signOut} of ${s.name}`}
            onPress={() => setSigningOut(true)}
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
            setConfirming(true);
          }}
        />
      </View>
      <ConfirmSheet
        visible={signingOut}
        title={S.sources.signOutQuestion(s.name)}
        message={S.sources.signOutNote(s.name)}
        confirmLabel={S.account.signOut}
        cancelLabel={S.sources.staySignedIn}
        danger
        onConfirm={() => {
          setSigningOut(false);
          act(() => sources.signOut(s.id), "Signed out")();
        }}
        onCancel={() => setSigningOut(false)}
      />
      <ConfirmSheet
        visible={confirming}
        title={S.sources.removeQuestion(s.name)}
        message={S.sources.removeNote(s.name, new URL(s.url).host)}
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
