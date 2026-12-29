import { useCallback, useState } from "react";
import { StyleSheet } from "react-native";
import { securityEntryDetail, securityEntryText, timeAgo, whenShort } from "@cadenza/app-state";
import type { PasskeyList, SecurityEntry } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { openAccountPage, openExport } from "../../lib/exportPage";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { Gap, SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet, ThingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { AccountEmail } from "./AccountEmail";
import { DeleteAccountSheet } from "./DeleteAccountSheet";
import { useSectionData } from "./useSectionData";
import { useServerInfo } from "./useServerInfo";

const W = S.phoneSettings;

/** A source's settings → Account: the email, the passkeys, what happened to the sign-in, and deleting the account. */
export function AccountPage() {
  const { colors } = useTheme();
  const { client, serverUrl } = useApp();
  const info = useServerInfo();
  const isPublic = info?.caps.mode === "public";
  const [log, setLog] = useState<SecurityEntry[]>();
  const [keyId, setKeyId] = useState<string>();
  const [deleting, setDeleting] = useState(false);
  const fetchKeys = useCallback(async () => (isPublic ? client.call("passkeys") : null), [client, isPublic]);
  const { data, busy, error, setError, act } = useSectionData<PasskeyList | null>("signin", fetchKeys);
  const keys = data?.passkeys ?? [];
  const key = keys.find((k) => k.id === keyId);
  const name = key && (key.name || W.passkey);
  // Both are made in the browser only.
  const replace = { label: W.replace, onPress: () => openAccountPage(serverUrl) };
  const openLog = () => {
    setError("");
    void client.call("security-log").then(
      (r) => setLog(r.entries),
      (e: unknown) => setError(errorText(e)),
    );
  };
  return (
    <>
      <AccountEmail canChange={isPublic} />
      {keys.length ? (
        <>
          <SettingLabel>{W.passkeys}</SettingLabel>
          <CellGroup testID="passkeys">
            {keys.flatMap((k) => [
              <SettingRow key={k.id} title={k.name || W.passkey} chevron onPress={() => setKeyId(k.id)} testID={`passkey-${k.id}`} />,
              k.legacy ? (
                <FaultRow key={`${k.id}/old`} who={k.name || W.passkey} words={W.oldPasskey} fix={replace} testID={`old-passkey-${k.id}`} />
              ) : null,
            ])}
          </CellGroup>
        </>
      ) : null}
      {isPublic ? (
        <>
          <Gap />
          <CellGroup>
            {data?.old_recovery_codes ? (
              <FaultRow words={W.oldCodes} fix={replace} testID="old-codes" />
            ) : (
              <SettingRow title={W.recoveryCodes} value={W.onTheWeb} />
            )}
            {data?.sso ? (
              <SettingRow
                title={data.sso.name}
                value={data.sso.connected ? S.companySignin.connected : S.companySignin.connect}
                out={!data.sso.connected}
                onPress={data.sso.connected ? undefined : () => openAccountPage(serverUrl)}
                testID="company-account"
              />
            ) : null}
          </CellGroup>
          <Gap />
          <CellGroup testID="security">
            <SettingRow title={W.securityLog} chevron onPress={openLog} testID="security-log" />
          </CellGroup>
        </>
      ) : null}
      {error && !key ? <Note tone="error">{error}</Note> : null}
      {info?.role && info.role !== "owner" ? (
        <>
          <Gap />
          <CellGroup>
            <SettingRow title={W.deleteAccount} tone="danger" onPress={() => setDeleting(true)} testID="delete-account" />
          </CellGroup>
        </>
      ) : null}
      <ThingSheet
        name={name}
        ask={W.removeAsk(name ?? "")}
        verb={W.remove}
        busy={busy}
        error={error}
        onYes={() => key && void act(() => client.call("passkey-remove", { params: { id: key.id } }), "Passkey removed")}
        onClose={() => {
          setKeyId(undefined);
          setError("");
        }}
      >
        <CellGroup>
          <SettingRow title={W.added} value={key && whenShort(key.created_at, true)} />
        </CellGroup>
      </ThingSheet>
      <SettingSheet visible={!!log} title={W.securityLog} onClose={() => setLog(undefined)} testID="security-log-sheet">
        <CellGroup>
          {(log ?? []).slice(0, 50).map((e) => (
            <Cell
              key={e.id}
              title={securityEntryText(e)}
              sub={securityEntryDetail(e) || undefined}
              right={<Text style={[styles.mono, { color: colors.muted }]}>{timeAgo(e.at)}</Text>}
            />
          ))}
          {log && !log.length ? <SettingRow title="Nothing yet" /> : null}
        </CellGroup>
      </SettingSheet>
      <DeleteAccountSheet visible={deleting} onClose={() => setDeleting(false)} onExport={() => openExport(serverUrl)} />
    </>
  );
}

const styles = StyleSheet.create({ mono: { fontFamily: MONO, fontSize: 12 } });
