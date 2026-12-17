import { useEffect, useState } from "react";
import { ActivityIndicator, StyleSheet, Text, View } from "react-native";
import { DeviceRefusedError, requestApproval, waitForApproval, type DeviceSignIn } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Message } from "../../ui/Message";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/**
 * Approve this phone: a Local mode server approves each new phone once
 * (R67). This phone asks under its name, shows the code large, and waits
 * until the owner approves it on a computer that already uses the server.
 */
export function DeviceWait(props: {
  url: string;
  name: string;
  onApproved: (s: DeviceSignIn) => void;
  onCancel: () => void;
  /** A note about the connection, e.g. that plain http isn't encrypted. */
  warning?: string;
  /** Set when the server also takes its owner password. */
  onPassword?: () => void;
}) {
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
    <StepScreen title={S.onboarding.approveTitle} onBack={props.onCancel} note={S.onboarding.approveHow(name)}>
      <View style={styles.codeBox}>
        {code ? (
          <Text testID="device-code" accessibilityLabel={`Code ${code}`} selectable style={[styles.code, { color: colors.text }]}>
            {code}
          </Text>
        ) : (
          <ActivityIndicator color={colors.muted} />
        )}
      </View>
      {error ? (
        <>
          <Message kind="error">{error}</Message>
          <CardButton label={S.onboarding.askAgain} primary onPress={() => setAttempt((n) => n + 1)} testID="device-retry" />
        </>
      ) : (
        <View style={styles.row} accessibilityLiveRegion="polite">
          <ActivityIndicator color={colors.muted} size="small" />
          <Text style={[styles.waiting, { color: colors.muted }]}>{S.onboarding.waiting}</Text>
        </View>
      )}
      {props.warning ? <Message>{props.warning}</Message> : null}
      <CardButton label={S.onboarding.cancel} onPress={props.onCancel} testID="device-cancel" />
      {props.onPassword ? <TextLink testID="use-password" label={S.onboarding.usePassword} onPress={props.onPassword} /> : null}
    </StepScreen>
  );
}

const styles = StyleSheet.create({
  codeBox: { minHeight: 72, alignItems: "center", justifyContent: "center" },
  code: { fontFamily: MONO, fontSize: 36, fontWeight: "700", letterSpacing: 4, textAlign: "center" },
  row: { flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 8, minHeight: 44 },
  waiting: { fontFamily: MONO, fontSize: 14 },
});
