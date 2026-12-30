import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { leavingWords } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSheet } from "../../ui/SettingSheet";
import { lostHere } from "../sources/waitingHere";
import { useSignInAgain } from "./useSignInAgain";

/**
 * True when the server refused because the sign-in is too old to delete an account (it wants one from the last few minutes).
 * @internal Exported for its tests.
 */
export function needsFreshSignIn(e: unknown): boolean {
  return e instanceof ApiError && e.status === 403 && /sign-in from the last/i.test(e.message);
}

/**
 * The "Delete account?" sheet. The server wants the email typed and a sign-in from the last 10 minutes, so an older
 * sign-in is offered a fresh one.
 */
export function DeleteAccountSheet(props: { visible: boolean; onClose: () => void; onExport: () => void }) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { sources, nav } = useShell();
  const signInAgain = useSignInAgain();
  const [email, setEmail] = useState<string | null>(null);
  const [lost, setLost] = useState<string>();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);

  useEffect(() => {
    if (!props.visible) return;
    let open = true;
    setEmail(null);
    setLost(undefined);
    setTyped("");
    setError("");
    setStale(false);
    Promise.all([client.call("me"), lostHere(sourceId, "Deleting your account")]).then(
      ([m, words]) => {
        if (!open) return;
        setEmail(m.email || m.owner_id);
        setLost(words);
      },
      (e: unknown) => open && setError(errorText(e)),
    );
    return () => {
      open = false;
    };
  }, [client, sourceId, props.visible]);

  const want = (email ?? "").trim().toLowerCase();
  const ok = !!want && typed.trim().toLowerCase() === want;

  async function go() {
    setBusy(true);
    setError("");
    try {
      const waits = await lostHere(sourceId, "Deleting your account");
      if (waits && waits !== lost) {
        setLost(waits);
        return setError(leavingWords.changed);
      }
      await client.call("account-delete", { body: { confirm: typed.trim() } });
      props.onClose();
      await sources.remove(sourceId);
      nav({ type: "reset", screen: { name: "library" } });
    } catch (e) {
      setStale(needsFreshSignIn(e));
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const again = () => {
    props.onClose();
    void signInAgain();
  };

  return (
    <SettingSheet
      visible={props.visible}
      title="Delete account?"
      close={S.phoneSettings.cancel}
      onClose={props.onClose}
      testID="delete-account-sheet"
      act={<Button title="Delete account" kind="danger" disabled={!ok} busy={busy} onPress={() => void go()} testID="delete-go" />}
    >
      <Text style={[styles.hint, { color: colors.text2 }]}>
        This deletes everything in your account: artifacts, files, devices, access you gave and contacts. Agents lose access right away.
      </Text>
      {lost ? <Note>{lost}</Note> : null}
      <Button title="Open export in browser" onPress={props.onExport} testID="delete-export" />
      <Text style={[styles.hint, { color: colors.text2 }]}>Export first. Notes saved only on this phone aren&apos;t included.</Text>
      <Field
        label={email ? `Type ${email} to confirm` : "Type your email to confirm"}
        value={typed}
        onChangeText={setTyped}
        autoCapitalize="none"
        autoCorrect={false}
        testID="delete-confirm"
      />
      {error ? <Note tone="error">{error}</Note> : null}
      {stale ? <Button title="Sign in again" kind="primary" onPress={again} testID="delete-signin" /> : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
