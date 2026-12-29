import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ActivityIndicator, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { DeviceRefusedError, cancelApproval, requestApproval, spellCode, waitForApproval, type DeviceSignIn } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import type { DeviceRequestOutput } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { homeFetch } from "../../lib/homeFetch";
import { signInClient } from "../../lib/signInClient";
import { installIdFor } from "../../native/installId";
import { MONO, useTheme } from "../../theme";
import { Message } from "../../ui/Message";
import { LiveText } from "../../ui/spoken";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/**
 * Approve this phone: it shows a code and waits until a device that is already signed in approves it. A Local mode
 * server approves each new phone this way; on a Public mode server it signs the phone in to the approver's account.
 * Leaving the screen tells the server, so a code nobody is waiting on can't be approved later.
 */
export function DeviceWait(props: {
  url: string;
  route?: { check: () => Promise<string>; current: { url: string } };
  name: string;
  /** A Public mode server: a device signed in to the person's own account approves, by typing the code. */
  account?: boolean;
  /** Saves the approved phone; a rejection is shown here with Try again. */
  onApproved: (s: DeviceSignIn) => Promise<void>;
  onCancel: () => void;
  /** A note about the connection, e.g. that plain http isn't encrypted. */
  warning?: string;
  /** Set when the server also takes its owner password. */
  onPassword?: () => void;
  /** Shown under the code: what else to use the source for. */
  extra?: ReactNode;
}) {
  const { colors } = useTheme();
  const { url, name, route } = props;
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  // An approval this phone couldn't save yet (secure storage, a conflict): Try again saves it again.
  const [unsaved, setUnsaved] = useState<DeviceSignIn | null>(null);
  const [saving, setSaving] = useState(false);
  // An approval into an account (Public mode), shown before it is saved so the person can check it is theirs.
  const [joined, setJoined] = useState<DeviceSignIn | null>(null);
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
    // The request this phone is waiting on, until it is answered.
    let waiting: DeviceRequestOutput | null = null;
    const client = signInClient(url, route?.check);
    setCode("");
    setError("");
    setUnsaved(null);
    setJoined(null);
    void (async () => {
      try {
        const installId = await installIdFor(url).catch(() => "");
        if (stopped) return;
        const req = await requestApproval(client, { name, installId, kind: "phone" });
        if (stopped) return void cancelApproval(client, req);
        waiting = req;
        setCode(req.code);
        const signIn = await waitForApproval(client, req, { cancelled: () => stopped });
        waiting = null;
        // Cancelled, or left for the password, while the last poll was answering.
        if (stopped) return;
        if (signIn.account) setJoined(signIn);
        else await save(signIn);
      } catch (err) {
        const refused = err instanceof DeviceRefusedError;
        // Denied or run out: nothing is left to cancel. After any other failure the request may still be waiting.
        if (refused) waiting = null;
        if (!stopped && !(refused && err.reason === "cancelled")) setError(errorText(err));
      }
    })();
    return () => {
      stopped = true;
      if (waiting) void cancelApproval(client, waiting);
    };
  }, [url, name, attempt, save, route]);

  // Not their account: sign the phone out of it and ask for a new code.
  async function notMine(s: DeviceSignIn) {
    setJoined(null);
    await createClient({ baseUrl: route?.current.url ?? url, token: () => s.token, fetch: homeFetch() })
      .call("logout")
      .catch(() => undefined);
    setAttempt((n) => n + 1);
  }

  if (joined)
    return (
      <StepScreen title={S.onboarding.codeTitle} onBack={() => void notMine(joined)} note={S.onboarding.signedInCheck}>
        <Text testID="device-account" style={[styles.account, { color: colors.text }]}>
          {S.onboarding.signedInAs(joined.account ?? "")}
        </Text>
        <CardButton
          label={S.onboarding.continue}
          primary
          busy={saving}
          onPress={() => {
            setJoined(null);
            void save(joined);
          }}
          testID="device-continue"
        />
        <TextLink testID="device-not-me" label={S.onboarding.notYou} onPress={() => void notMine(joined)} />
      </StepScreen>
    );

  return (
    <StepScreen
      title={props.account ? S.onboarding.codeTitle : S.onboarding.approveTitle}
      onBack={props.onCancel}
      note={props.account ? S.onboarding.codeHow : S.onboarding.approveHow(name)}
    >
      <View style={styles.codeBox}>
        {code ? (
          <LiveText
            testID="device-code"
            accessibilityLabel={`Code ${spellCode(code)}`}
            selectable
            style={[styles.code, { color: colors.text }]}
          >
            {code}
          </LiveText>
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
        <View style={styles.row}>
          <ActivityIndicator color={colors.muted} size="small" />
          <LiveText style={[styles.waiting, { color: colors.muted }]}>{S.onboarding.waiting}</LiveText>
        </View>
      )}
      {props.warning ? <Message>{props.warning}</Message> : null}
      {props.extra}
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
  account: { fontFamily: MONO, fontSize: 16, fontWeight: "700", textAlign: "center" },
});
