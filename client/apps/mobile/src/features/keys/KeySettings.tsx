/** One source's Keys for agents. Loaded only for a source that offers it, with its words. */
import { useState } from "react";
import { ScrollView, View } from "react-native";
import { stopLine } from "@cadenza/app-state/keys/card";
import { keyPins, type KeyPlace, type KeyTools } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { ScreenBar } from "../settings/ScreenBar";
import { KeyComputers } from "./KeyComputers";
import { KeyHistory } from "./KeyHistory";
import { KeyRequest } from "./KeyRequest";
import { cryptoWithoutParts, phoneWithoutParts } from "./phone";
import { phonePins } from "./pinStore";

export const title: string = agentKeys.title;
export const hint: string = agentKeys.hint;

const VIEWS = [
  { value: "computers", label: agentKeys.computers },
  { value: "history", label: agentKeys.history },
] as const;

const tools: KeyTools = { crypto: cryptoWithoutParts, pins: keyPins, store: phonePins };

/** machine: open the computers at this one. request: a tapped notification is about this one. */
export function KeySettings({ machine, request, onBack }: { machine?: string; request?: string; onBack: () => void }) {
  const { colors } = useTheme();
  const [at, setAt] = useState<KeyPlace>({ view: request ? "history" : "computers", machine, request });
  const toComputer = (id: string) => setAt({ view: "computers", machine: id });
  return (
    <View testID="agent-keys" style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title={agentKeys.title} backLabel={agentKeys.back} onBack={onBack} />
      <ScrollView testID="agent-keys-scroll" keyboardShouldPersistTaps="handled" contentContainerStyle={{ padding: 16 }}>
        <Segmented label={agentKeys.show} options={VIEWS} value={at.view} onChange={(view) => setAt({ view })} />
        {at.request ? (
          <>
            <LinkButton label={agentKeys.toHistory} onPress={() => setAt({ view: "history" })} />
            <KeyRequest {...tools} phone={phoneWithoutParts} id={at.request} onOpenComputer={toComputer} />
          </>
        ) : at.view === "computers" ? (
          <>
            {phoneWithoutParts.takesKeys === false && <Note>{stopLine("cannot-hide")}</Note>}
            <KeyComputers {...tools} machine={at.machine} />
          </>
        ) : (
          <KeyHistory {...tools} onOpenComputer={toComputer} onOpenRequest={(request) => setAt({ view: "history", request })} />
        )}
      </ScrollView>
    </View>
  );
}
