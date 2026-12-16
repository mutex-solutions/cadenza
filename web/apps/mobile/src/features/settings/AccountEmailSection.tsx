import { useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import type { Me } from "@cadenza/app-transport/api";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";

/** Settings → Email: a pending address waiting for its verification link. */
export function AccountEmailSection() {
  const { colors } = useTheme();
  const { client } = useApp();
  const [me, setMe] = useState<Me | null>(null);
  const [busy, setBusy] = useState(false);
  const [info, setInfo] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    void client.call("me").then(
      (m) => live && setMe(m),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);

  async function resend() {
    setBusy(true);
    setError("");
    setInfo("");
    try {
      await client.call("email-verify-resend");
      setInfo("Verification email sent. Check your inbox.");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  if (!me?.pending_email) return null;
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        Email
      </Text>
      <Text style={[styles.p, { color: colors.muted }]}>Waiting for you to verify {me.pending_email}. Check your inbox for the link.</Text>
      <Button title="Resend email" disabled={busy} onPress={() => void resend()} />
      {info ? <Message>{info}</Message> : null}
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8, marginTop: 12 },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700" },
  p: { fontFamily: MONO, fontSize: 13 },
});
