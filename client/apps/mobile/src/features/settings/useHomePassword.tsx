import { useCallback, useEffect, useState } from "react";
import { AppState } from "react-native";
import { homePasswordControl } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSwitch } from "../../ui/SettingChoice";
import { SettingSheet } from "../../ui/SettingSheet";
import { useSectionData } from "./useSectionData";

/**
 * Server → Password sign-in at home, for the owner of a Local server: a change asks for the password first. Null where there
 * is nothing to choose: a group draws no line for what isn't there.
 */
export function useHomePassword(offered: boolean) {
  const { client } = useApp();
  const load = useCallback(async () => (offered ? client.call("signin-settings") : null), [client, offered]);
  const { data, busy, error, setError, act, reload } = useSectionData("home-password", load);
  const [target, setTarget] = useState<boolean | null>(null);
  const [password, setPassword] = useState("");
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => state === "active" && void reload());
    return () => sub.remove();
  }, [reload]);
  const control = homePasswordControl(data);
  if (!control) return null;
  // Why it can't be switched on, or does nothing.
  const why = control.hint ?? (control.note === "homeUnavailable" ? control.note : undefined);
  const close = () => {
    setTarget(null);
    setPassword("");
    setError("");
  };
  const save = () => {
    if (target === null || !password || busy) return;
    void act(async () => {
      await client.call("signin-settings-change", { body: { home_password: target, current_password: password } });
      close();
    }, S.settings.homeSaved);
  };
  return (
    <>
      <SettingSwitch
        title={S.settings.homePassword}
        sub={why && S.phoneSettings[why]}
        value={control.on}
        disabled={control.disabled || busy}
        onChange={setTarget}
        testID="home-password"
      />
      <SettingSheet
        visible={target !== null}
        title={S.settings.homeConfirm}
        close={S.phoneSettings.cancel}
        onClose={close}
        act={<Button kind="primary" title={target ? "Turn on" : "Turn off"} busy={busy} disabled={!password} onPress={save} />}
      >
        {target && <Note tone="strong">{S.settings.homeWarning}</Note>}
        <Field label="Current password" value={password} onChangeText={setPassword} secureTextEntry autoCapitalize="none" error={error} />
      </SettingSheet>
    </>
  );
}
