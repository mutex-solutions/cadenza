import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { ApiError } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/**
 * True when the server refused because the sign-in is older than it allows
 * for deleting an account (it wants one from the last few minutes).
 * @internal Exported for its tests.
 */
export function needsFreshSignIn(e: unknown): boolean {
  return e instanceof ApiError && e.status === 403 && /sign-in from the last/i.test(e.message);
}

/**
 * The mock's "Delete your account?" sheet. The server wants the account's
 * email typed to confirm and a sign-in from the last 10 minutes; when the
 * sign-in is older, the sheet offers to sign in again.
 */
export function DeleteAccountSheet(props: { visible: boolean; onClose: () => void; onExport: () => void }) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { sources, nav } = useShell();
  const [email, setEmail] = useState<string | null>(null);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);

  useEffect(() => {
    if (!props.visible) return;
    setTyped("");
    setError("");
    setStale(false);
    client.call("me").then(
      (m) => setEmail(m.email || m.owner_id),
      (e: unknown) => setError(errorText(e)),
    );
  }, [client, props.visible]);

  const want = (email ?? "").trim().toLowerCase();
  const ok = !!want && typed.trim().toLowerCase() === want;

  async function go() {
    setBusy(true);
    setError("");
    try {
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

  async function signInAgain() {
    props.onClose();
    await sources.signOut(sourceId);
    nav({ type: "push", screen: { name: "sources" } });
  }

  return (
    <Sheet visible={props.visible} title="Delete your account?" onClose={props.onClose} testID="delete-account-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>
        Everything in your account is removed: artifacts, files, devices, permissions and contacts. Agents lose access at once.
      </Text>
      <Button title="Export everything first" onPress={props.onExport} testID="delete-export" />
      <Field
        label={email ? `Type ${email} to confirm` : "Type your email to confirm"}
        value={typed}
        onChangeText={setTyped}
        autoCapitalize="none"
        autoCorrect={false}
        testID="delete-confirm"
      />
      {error ? <Note tone="error">{error}</Note> : null}
      {stale ? <Button title="Sign in again" kind="primary" onPress={() => void signInAgain()} testID="delete-signin" /> : null}
      <Button title="Delete account" kind="danger" disabled={!ok} busy={busy} onPress={() => void go()} testID="delete-go" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
