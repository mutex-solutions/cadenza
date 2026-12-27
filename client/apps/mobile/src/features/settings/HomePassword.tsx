import { useCallback, useEffect, useState } from "react";
import { AppState } from "react-native";
import { homePasswordControl } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SwitchCell } from "../../ui/SwitchCell";
import { useSectionData } from "./useSectionData";

/** Confirm a change on this Local server without changing any other sign-in method. */
export function HomePassword({ title }: { title: string }) {
  const { client } = useApp();
  const load = useCallback(() => client.call("signin-settings"), [client]);
  const { data, busy, error, setError, act, reload } = useSectionData("home-password", load);
  const [target, setTarget] = useState<boolean | null>(null);
  const [password, setPassword] = useState("");
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => state === "active" && void reload());
    return () => sub.remove();
  }, [reload]);
  const control = homePasswordControl(data);
  if (!control) return null;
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
      <SectionLabel>{title}</SectionLabel>
      <CellGroup>
        <SwitchCell
          title={S.settings.homePassword}
          sub={S.settings[control.hint ?? control.note]}
          value={control.on}
          disabled={control.disabled || busy}
          onChange={setTarget}
        />
      </CellGroup>
      {control.detail && <Note>{S.settings[control.detail]}</Note>}
      {control.warn && target === null && <Note>{S.settings.homeWarning}</Note>}
      <Sheet
        visible={target !== null}
        title={S.settings.homeConfirm}
        onClose={close}
        footer={<Button kind="primary" title={target ? "Turn on" : "Turn off"} busy={busy} disabled={!password} onPress={save} />}
      >
        {target && <Note tone="strong">{S.settings.homeWarning}</Note>}
        <Field label="Current password" value={password} onChangeText={setPassword} secureTextEntry autoCapitalize="none" error={error} />
      </Sheet>
    </>
  );
}
