import { useCallback, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agoText, securityEntryDetail, securityEntryText, timeAgo } from "@cadenza/app-state";
import type { PasskeyView, SecurityEntry } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { useSectionData } from "./useSectionData";

/** Settings → Sign-in: your passkeys and security log; signed-in phones and browsers are under Clients. Server-wide methods are in the web admin. */
export function SignInSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const [log, setLog] = useState<SecurityEntry[] | null>(null);
  const fetchKeys = useCallback(async () => (await client.call("passkeys")).passkeys, [client]);
  const { data: keys, ownError, busy, error, setError, act } = useSectionData<PasskeyView[]>("signin", fetchKeys);

  const openLog = () =>
    void client.call("security-log").then(
      (r) => setLog(r.entries),
      (e: unknown) => setError(errorText(e)),
    );

  if (!keys) return ownError ? <Note tone="error">{ownError}</Note> : null;
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup testID="passkeys">
        {keys.length ? (
          keys.map((k) => (
            <Cell
              key={k.id}
              icon="key"
              title={k.name || "Passkey"}
              sub={`${k.synced ? "Synced" : "This device only"} · added ${agoText(k.created_at)}`}
              right={
                <LinkButton
                  label="Remove"
                  danger
                  disabled={busy}
                  accessibilityLabel={`Remove passkey ${k.name}`}
                  onPress={() => void act(() => client.call("passkey-remove", { params: { id: k.id } }), "Passkey removed")}
                />
              }
            />
          ))
        ) : (
          <Cell icon="key" title="Passkeys" sub="None yet. The safest way in: add one from the web app on this phone." />
        )}
      </CellGroup>
      <CellGroup style={{ marginTop: 12 }}>
        <Cell title="Security log" sub="Sign-ins, failures and setting changes." chevron onPress={openLog} testID="security-log" />
      </CellGroup>
      {error ? <Note tone="error">{error}</Note> : null}
      <Sheet visible={log !== null} title="Security log" onClose={() => setLog(null)} testID="security-log-sheet">
        <CellGroup>
          {(log ?? []).slice(0, 50).map((e) => (
            <Cell
              key={e.id}
              title={securityEntryText(e)}
              sub={securityEntryDetail(e) || undefined}
              right={<Text style={[styles.mono, { color: colors.muted }]}>{timeAgo(e.at)}</Text>}
            />
          ))}
          {log && !log.length ? <Cell title="Nothing yet" /> : null}
        </CellGroup>
      </Sheet>
    </View>
  );
}

const styles = StyleSheet.create({
  mono: { fontFamily: MONO, fontSize: 12 },
});
