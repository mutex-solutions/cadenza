import { useEffect, useState } from "react";
import { AppState } from "react-native";
import { S } from "@cadenza/strings";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { useDiscovery } from "../../native/discovery";
import { Field } from "../../ui/Field";
import { CardButton } from "../artifact/CardButton";
import { FoundOnNetwork } from "./FoundOnNetwork";
import { StepScreen } from "./StepScreen";

/** AppState is null before its first event on some platforms; treat that as active. */
function isAppActive(state: string | null | undefined): boolean {
  return state === "active" || state == null;
}

/**
 * Connect your server: servers found on this Wi-Fi, or a typed address. Discovery runs only when asked, while this
 * screen is open, the app is in front and nothing is being checked.
 */
export function ConnectScreen(props: {
  initialUrl?: string;
  /** Look for servers on this Wi-Fi (the phone asks to allow it the first time). */
  discover: boolean;
  /** The line under the bar: why the phone asks, or which server a link named. */
  note?: string;
  /** A server's address is being checked. */
  checking: boolean;
  error?: string;
  onSubmit: (address: string) => void;
  onBack: () => void;
}) {
  const [address, setAddress] = useState(props.initialUrl ?? "");
  // What was pressed, so only that shows the spinner: "typed" or a found server's url.
  const [via, setVia] = useState("");
  const [found, setFound] = useState<DiscoveredServer[]>([]);
  const [appActive, setAppActive] = useState(() => isAppActive(AppState.currentState));
  // Retry restarts discovery: the hook stops while paused and starts again when it resumes.
  const [paused, setPaused] = useState(false);
  useEffect(() => {
    if (!paused) return;
    const t = setTimeout(() => setPaused(false), 300);
    return () => clearTimeout(t);
  }, [paused]);
  const { servers, failed } = useDiscovery(props.discover && appActive && !props.checking && !paused);

  useEffect(() => {
    const subscription = AppState.addEventListener("change", (state) => setAppActive(isAppActive(state)));
    return () => subscription?.remove();
  }, []);

  const submit = (value: string, from: string) => {
    if (props.checking) return; // a second Return or tap while checking
    setVia(from);
    setFound(servers);
    props.onSubmit(value);
  };
  const visible = props.checking ? found : servers;
  return (
    <StepScreen
      title={S.onboarding.connect}
      onBack={props.onBack}
      note={props.note}
      form={
        <>
          <Field
            testID="server-url"
            label={visible.length > 0 ? S.onboarding.orAddress : S.onboarding.address}
            value={address}
            onChangeText={setAddress}
            placeholder={S.onboarding.addressPlaceholder}
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="url"
            returnKeyType="go"
            onSubmitEditing={() => submit(address, "typed")}
            error={props.error}
          />
          <CardButton
            testID="connect-continue"
            label={S.onboarding.continue}
            primary
            busy={props.checking && via === "typed"}
            disabled={props.checking}
            onPress={() => submit(address, "typed")}
          />
        </>
      }
    >
      <FoundOnNetwork
        servers={visible}
        scanning={props.discover && appActive && !props.checking && !failed}
        busyUrl={props.checking ? via : undefined}
        onChoose={(server: DiscoveredServer) => submit(server.url, server.url)}
        failed={props.discover && failed}
        onRetry={props.discover && !props.checking ? () => setPaused(true) : undefined}
      />
    </StepScreen>
  );
}
