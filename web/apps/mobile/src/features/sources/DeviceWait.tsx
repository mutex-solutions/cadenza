import { useEffect, useState } from "react";
import { ActivityIndicator, StyleSheet, Text, View } from "react-native";
import { DeviceRefusedError, requestApproval, waitForApproval, type DeviceSignIn } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { Message } from "../../components/ui";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { CardButton } from "../artifact/CardButton";

/**
 * A Local mode server approves each new phone once (R67): this phone asks,
 * shows the code, and waits until a device the owner trusts approves it.
 */
export function DeviceWait(props: { url: string; name: string; onApproved: (s: DeviceSignIn) => void; onCancel: () => void }) {
  const { colors } = useTheme();
  const { url, name, onApproved } = props;
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let stopped = false;
    const client = createClient({ baseUrl: url, token: () => null });
    setCode("");
    setError("");
    void (async () => {
      try {
        const req = await requestApproval(client, name);
        if (stopped) return;
        setCode(req.code);
        const signIn = await waitForApproval(client, req, { cancelled: () => stopped });
        onApproved(signIn);
      } catch (err) {
        if (!stopped && !(err instanceof DeviceRefusedError && err.reason === "cancelled")) setError(errorText(err));
      }
    })();
    return () => {
      stopped = true;
    };
  }, [url, name, onApproved, attempt]);

  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        Approve this phone
      </Text>
      <Text style={[styles.p, { color: colors.muted }]}>
        On a device you already use with this server, open Settings → Devices → Connect a phone or browser, and check this code.
      </Text>
      {code ? (
        <Text testID="device-code" accessibilityLabel={`Code ${code}`} style={[styles.code, { color: colors.text }]}>
          {code}
        </Text>
      ) : null}
      {error ? (
        <>
          <Message kind="error">{error}</Message>
          <CardButton label="Ask again" primary onPress={() => setAttempt((n) => n + 1)} testID="device-retry" />
        </>
      ) : (
        <View style={styles.row} accessibilityLiveRegion="polite">
          <ActivityIndicator color={colors.muted} />
          <Text style={[styles.p, { color: colors.muted }]}>Waiting for approval…</Text>
        </View>
      )}
      <CardButton label="Cancel" onPress={props.onCancel} testID="device-cancel" />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 12 },
  h: { fontFamily: MONO, fontSize: 20, fontWeight: "700" },
  p: { fontFamily: MONO, fontSize: 13 },
  code: { fontFamily: MONO, fontSize: 32, fontWeight: "700", letterSpacing: 4, textAlign: "center", marginVertical: 12 },
  row: { flexDirection: "row", alignItems: "center", gap: 8 },
});
