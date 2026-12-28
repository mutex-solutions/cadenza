import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { looksLikeEmail, needsFreshSignIn } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { useSignInAgain } from "./useSignInAgain";

const T = S.accountEmail;

/**
 * The "Change email" sheet: the new address gets a link, and the email changes when it is opened. The server wants a
 * sign-in from the last 10 minutes, so an older one is offered a fresh one.
 */
export function ChangeEmailSheet(props: { title: string; visible: boolean; onClose: () => void; onSent: (addr: string) => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const signInAgain = useSignInAgain();
  const [typed, setTyped] = useState("");
  const [bad, setBad] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);

  useEffect(() => {
    if (!props.visible) return;
    setTyped("");
    setBad(false);
    setError("");
    setStale(false);
  }, [props.visible]);

  async function send() {
    const addr = typed.trim();
    setBad(!looksLikeEmail(addr));
    if (!looksLikeEmail(addr)) return;
    setBusy(true);
    setError("");
    try {
      await client.call("email-address", { body: { email: addr } });
      props.onSent(addr);
    } catch (e) {
      setStale(needsFreshSignIn(e));
      setError(needsFreshSignIn(e) ? T.stale : errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <SettingSheet
      visible={props.visible}
      title={props.title}
      close={S.phoneSettings.cancel}
      onClose={props.onClose}
      testID="change-email-sheet"
      act={<Button title={T.send} kind="primary" busy={busy} onPress={() => void send()} testID="change-email-send" />}
    >
      <Text style={[styles.hint, { color: colors.text2 }]}>{T.hint}</Text>
      <Field
        label={T.field}
        value={typed}
        onChangeText={setTyped}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="email-address"
        autoComplete="email"
        error={bad ? S.onboarding.badEmail : undefined}
        testID="change-email-field"
      />
      {error ? <Note tone="error">{error}</Note> : null}
      {stale ? (
        <Button
          title={T.signInAgain}
          onPress={() => {
            props.onClose();
            void signInAgain();
          }}
          testID="change-email-signin"
        />
      ) : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
