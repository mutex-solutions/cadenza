import { useCallback, useEffect, useState } from "react";
import { AppState, KeyboardAvoidingView, Pressable, ScrollView, StyleSheet, Text } from "react-native";
import { checkServerUrl, type DeviceSignIn } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { Field } from "../../ui/Field";
import { Message } from "../../ui/Message";
import { errorText } from "../../context";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import type { SourceToken } from "../../lib/sourceStore";
import { signInInBrowser } from "../../native/browserSignIn";
import { deviceName } from "../../native/deviceName";
import { useDiscovery } from "../../native/discovery";
import { MONO, useTheme } from "../../theme";
import { CardButton } from "../artifact/CardButton";
import { DeviceWait } from "./DeviceWait";
import { FoundOnNetwork } from "./FoundOnNetwork";

const FOUND_NOTE = "Found on your network";

/** AppState is null before its first event on some platforms; treat that as active. */
function isAppActive(state: string | null | undefined): boolean {
  return state === "active" || state == null;
}

/**
 * Add a source and sign in (R43, R51): offers servers found on the local
 * network as suggestions, then signs in through the server's own page in the
 * browser (passkey, email link, SSO), which comes back to the app; a Local
 * mode server approves the phone from a trusted device instead (R67); and a
 * server still on a v0.1 password takes the password here.
 */
export function SignInScreen(props: {
  initialUrl?: string;
  first: boolean;
  onDone: (url: string, token: SourceToken) => Promise<void>;
  onCancel?: () => void;
}) {
  const { colors } = useTheme();
  const [url, setUrl] = useState(props.initialUrl ?? "");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const [foundNote, setFoundNote] = useState(false);
  const [scanning, setScanning] = useState(true);
  const [appActive, setAppActive] = useState(() => isAppActive(AppState.currentState));
  const [approving, setApproving] = useState<string | null>(null);
  const discovering = scanning && !approving && !busy && appActive;
  const { servers, failed } = useDiscovery(discovering);
  const { onDone } = props;

  useEffect(() => {
    const subscription = AppState.addEventListener("change", (state) => setAppActive(isAppActive(state)));
    return () => subscription?.remove();
  }, []);

  function choose(server: DiscoveredServer) {
    setUrl(server.url);
    setFoundNote(true);
    setError("");
    setInfo("");
    setScanning(false);
  }

  function typeUrl(next: string) {
    setUrl(next);
    setFoundNote(false);
    if (!next.trim()) setScanning(true);
  }
  const approved = useCallback(
    (s: DeviceSignIn) => {
      if (!approving) return;
      const token: SourceToken = s.deviceId
        ? { kind: "password", token: s.token, deviceId: s.deviceId }
        : { kind: "password", token: s.token };
      void onDone(approving, token).catch((err: unknown) => setError(errorText(err)));
      setApproving(null);
    },
    [approving, onDone],
  );

  async function run(how: "browser" | "password") {
    setError("");
    setInfo("");
    const check = checkServerUrl(url);
    if (!check.ok) return setError(check.error);
    if (check.warning) setInfo(check.warning);
    setBusy(true);
    try {
      if (how === "browser" && (await serverMode(check.url)) === "local") return setApproving(check.url);
      const token = how === "browser" ? await signInInBrowser(check.url) : await passwordLogin(check.url, password);
      if (token) await props.onDone(check.url, token);
      setPassword("");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <KeyboardAvoidingView behavior="height" style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScrollView contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        {approving ? (
          <DeviceWait url={approving} name={deviceName()} onApproved={approved} onCancel={() => setApproving(null)} />
        ) : (
          <>
            <Text accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
              {props.first ? "Cadenza" : "Add a source"}
            </Text>
            <Text style={[styles.lead, { color: colors.muted }]}>
              {props.first
                ? "See what your agents made, and answer what they ask."
                : "Your own server, cadenza.mutex.solutions, or your company's."}
            </Text>
            <FoundOnNetwork servers={servers} scanning={discovering && !failed} onChoose={choose} />
            <Field
              testID="server-url"
              label="Server address"
              value={url}
              onChangeText={typeUrl}
              placeholder="https://cadenza.example.com"
              autoCapitalize="none"
              autoCorrect={false}
              keyboardType="url"
            />
            {foundNote ? <Message>{FOUND_NOTE}</Message> : null}
            <CardButton
              label="Continue in the browser"
              primary
              busy={busy}
              disabled={!url}
              onPress={() => void run("browser")}
              testID="signin-browser"
            />
            <Text style={[styles.or, { color: colors.muted }]}>Server with a password</Text>
            <Field
              testID="password"
              label="Password"
              value={password}
              onChangeText={setPassword}
              secureTextEntry
              autoCapitalize="none"
              onSubmitEditing={() => void run("password")}
            />
            {info ? <Message>{info}</Message> : null}
            {error ? <Message kind="error">{error}</Message> : null}
            <CardButton
              testID="login"
              label={S.account.signIn}
              busy={busy}
              disabled={!url || !password}
              onPress={() => void run("password")}
            />
            {props.onCancel ? (
              <Pressable accessibilityRole="button" onPress={props.onCancel} style={styles.cancel}>
                <Text style={[styles.cancelText, { color: colors.accentInk }]}>Cancel</Text>
              </Pressable>
            ) : null}
          </>
        )}
      </ScrollView>
    </KeyboardAvoidingView>
  );
}

/** The server's mode: "local" approves devices instead of signing in. */
async function serverMode(url: string): Promise<string> {
  return (await createClient({ baseUrl: url, token: () => null }).call("version")).mode;
}

/** A v0.1 server's owner password: the session token it returns. */
async function passwordLogin(url: string, password: string): Promise<SourceToken> {
  const client = createClient({ baseUrl: url, token: () => null });
  const v = await client.call("version");
  if (v.setup_needed) throw new Error(`This server has no password yet. Open ${url} in a browser to set one, then sign in here.`);
  const out = await client.call("login", { body: { password } });
  return { kind: "password", token: out.token };
}

const styles = StyleSheet.create({
  wrap: { padding: 20, paddingTop: 56, gap: 10, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  h1: { fontFamily: MONO, fontSize: 28, fontWeight: "700" },
  lead: { fontFamily: MONO, fontSize: 14, marginBottom: 16 },
  or: { fontFamily: MONO, fontSize: 12, marginTop: 16 },
  cancel: { minHeight: 48, alignItems: "center", justifyContent: "center" },
  cancelText: { fontFamily: MONO, fontSize: 14 },
});
