import { useState } from "react";
import { S } from "@cadenza/strings";
import { Field } from "../../ui/Field";
import { Message } from "../../ui/Message";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/** Sign in with a password: a server still on its v0.1 owner password (R48), behind "Use a password instead". */
export function PasswordStep(props: {
  host: string;
  busy: boolean;
  error?: string;
  onSubmit: (password: string) => void;
  onBack: () => void;
}) {
  const [password, setPassword] = useState("");
  return (
    <StepScreen title={S.onboarding.passwordTitle} onBack={props.onBack} note={S.onboarding.passwordNote(props.host)}>
      <Field
        testID="password"
        label={S.onboarding.password}
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoCapitalize="none"
        returnKeyType="go"
        onSubmitEditing={() => password && props.onSubmit(password)}
      />
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      <CardButton
        testID="login"
        label={S.account.signIn}
        primary
        busy={props.busy}
        disabled={!password}
        onPress={() => props.onSubmit(password)}
      />
    </StepScreen>
  );
}
