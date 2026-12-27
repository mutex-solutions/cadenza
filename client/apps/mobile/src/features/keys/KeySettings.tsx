/** One source's Keys for agents. Loaded only for a source that offers it, with its words. */
import { useState } from "react";
import { ScrollView, View } from "react-native";
import { fakeKeyTools, type KeyPlace } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { useTheme } from "../../theme";
import { Segmented } from "../../ui/Segmented";
import { ScreenBar } from "../settings/ScreenBar";
import { KeyComputers } from "./KeyComputers";
import { KeyHistory } from "./KeyHistory";
import { KeyRequest } from "./KeyRequest";
import { phoneWithoutParts } from "./phone";

export const title: string = agentKeys.title;
export const hint: string = agentKeys.hint;

const VIEWS = [
  { value: "computers", label: agentKeys.computers },
  { value: "history", label: agentKeys.history },
] as const;

/** machine: open the computers at this one. request: a tapped notification is about this one. */
export function KeySettings({ machine, request, onBack }: { machine?: string; request?: string; onBack: () => void }) {
  const { colors } = useTheme();
  const [at, setAt] = useState<KeyPlace>({ view: request ? "history" : "computers", machine, request });
  const [tools] = useState(fakeKeyTools);
  const toComputer = (id: string) => setAt({ view: "computers", machine: id });
  return (
    <View testID="agent-keys" style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title={agentKeys.title} backLabel={agentKeys.back} onBack={onBack} />
      <ScrollView contentContainerStyle={{ padding: 16 }}>
        <Segmented label={agentKeys.show} options={VIEWS} value={at.view} onChange={(view) => setAt({ view })} />
        {at.request ? (
          <KeyRequest {...tools} phone={phoneWithoutParts} id={at.request} onOpenComputer={toComputer} />
        ) : at.view === "computers" ? (
          <KeyComputers {...tools} machine={at.machine} />
        ) : (
          <KeyHistory {...tools} onOpenComputer={toComputer} onOpenRequest={(request) => setAt({ view: "history", request })} />
        )}
      </ScrollView>
    </View>
  );
}
