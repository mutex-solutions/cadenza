import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { DeviceRefusedError, requestApproval, sourceApiUrl, waitForApproval, type DeviceSignIn } from "@cadenza/app-state";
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
  /** Saves the approved phone; a rejection is shown here with Try again. */
  onApproved: (s: DeviceSignIn) => Promise<void>;
  onCancel: () => void;
  /** A note about the connection, e.g. that plain http isn't encrypted. */
  warning?: string;
  /** Set when the server also takes its owner password. */
  onPassword?: () => void;
}) {
  const { colors } = useTheme();
  const { url, name } = props;
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  // An approval this phone couldn't save yet (secure storage, a conflict): Try again saves it again.
  const [unsaved, setUnsaved] = useState<DeviceSignIn | null>(null);
  const [saving, setSaving] = useState(false);
  // The latest save, without restarting the request when the parent re-renders.
  const onApproved = useRef(props.onApproved);
  onApproved.current = props.onApproved;
  const mounted = useRef(true);
  useEffect(
    () => () => {
      mounted.current = false;
    },
    [],
  );

  const save = useCallback(async (signIn: DeviceSignIn) => {
    setSaving(true);
    try {
      await onApproved.current(signIn);
      if (mounted.current) setUnsaved(null);
    } catch (err) {
      if (!mounted.current) return;
      setUnsaved(signIn);
      setError(errorText(err));
    } finally {
      if (mounted.current) setSaving(false);
    }
  }, []);

  useEffect(() => {
    let stopped = false;
    const client = createClient({ baseUrl: sourceApiUrl(url), token: () => null });
    setCode("");
    setError("");
    setUnsaved(null);
    void (async () => {
      try {
        const req = await requestApproval(client, name);
        if (stopped) return;
        setCode(req.code);
        const signIn = await waitForApproval(client, req, { cancelled: () => stopped });
        // Cancelled, or left for the password, while the last poll was answering.
        if (stopped) return;
        await save(signIn);
      } catch (err) {
        if (!stopped && !(err instanceof DeviceRefusedError && err.reason === "cancelled")) setError(errorText(err));
      }
    })();
    return () => {
      stopped = true;
    };
  }, [url, name, attempt, save]);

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
          {unsaved ? (
            <CardButton label={S.onboarding.tryAgain} primary busy={saving} onPress={() => void save(unsaved)} testID="device-save-retry" />
          ) : (
            <CardButton label={S.onboarding.askAgain} primary onPress={() => setAttempt((n) => n + 1)} testID="device-retry" />
          )}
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
