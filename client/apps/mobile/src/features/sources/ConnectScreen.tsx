import { useEffect, useState } from "react";
import { AppState } from "react-native";
import { S } from "@cadenza/strings";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { useDiscovery } from "../../native/discovery";
import { Field } from "../../ui/Field";
import { Message } from "../../ui/Message";
import { CardButton } from "../artifact/CardButton";
import { FoundOnNetwork } from "./FoundOnNetwork";
import { StepScreen } from "./StepScreen";

/** AppState is null before its first event on some platforms; treat that as active. */
function isAppActive(state: string | null | undefined): boolean {
  return state === "active" || state == null;
}

/**
 * Connect your server (R43): looks for servers on this Wi-Fi (the first time,
 * the phone asks to allow that; the note above says why), lists what it
 * finds, and takes a typed address, with or without its scheme. Discovery
 * runs only while this screen is open, the app is in front and nothing is
 * being checked.
 */
export function ConnectScreen(props: {
  initialUrl?: string;
  /** A server's address is being checked. */
  checking: boolean;
  error?: string;
  onSubmit: (address: string) => void;
  onBack: () => void;
}) {
  const [address, setAddress] = useState(props.initialUrl ?? "");
  // What was pressed, so only that shows the spinner: "typed" or a found server's url.
  const [via, setVia] = useState("");
  const [appActive, setAppActive] = useState(() => isAppActive(AppState.currentState));
  const { servers, failed } = useDiscovery(appActive && !props.checking);

  useEffect(() => {
    const subscription = AppState.addEventListener("change", (state) => setAppActive(isAppActive(state)));
    return () => subscription?.remove();
  }, []);

  const submit = (value: string, from: string) => {
    setVia(from);
    props.onSubmit(value);
  };
  return (
    <StepScreen title={S.onboarding.connect} onBack={props.onBack} note={S.onboarding.lanNote}>
      <FoundOnNetwork
        servers={servers}
        scanning={appActive && !props.checking && !failed}
        busyUrl={props.checking && via !== "typed" ? via : undefined}
        onChoose={(server: DiscoveredServer) => submit(server.url, server.url)}
      />
      <Field
        testID="server-url"
        label={servers.length > 0 ? S.onboarding.orAddress : S.onboarding.address}
        value={address}
        onChangeText={setAddress}
        placeholder={S.onboarding.addressPlaceholder}
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        returnKeyType="go"
        onSubmitEditing={() => submit(address, "typed")}
      />
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      <CardButton
        testID="connect-continue"
        label={S.onboarding.continue}
        primary
        busy={props.checking && via === "typed"}
        disabled={props.checking}
        onPress={() => submit(address, "typed")}
      />
    </StepScreen>
  );
}
