import { useEffect } from "react";
import { StyleSheet } from "react-native";
import { leaveWords } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../../theme";
import { SwitchCell } from "../../../ui/SwitchCell";
import { useAct } from "../../sharing/useAct";
import { errorText, useApp } from "../../../context";
import { PeopleRows } from "../../sharing/PeopleRows";
import { CellGroup } from "../../../ui/CellGroup";
import { LinkButton } from "../../../ui/LinkButton";
import { Sheet } from "../../../ui/Sheet";
import { SheetItem } from "../../../ui/SheetItem";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";
import type { Member } from "./useMembership";

/** Who is in somebody else's artifact, by name and with what each may do, and the way out. */
export function PeopleSheet(props: {
  member: Member & { id: string };
  onChanged: (agents?: boolean) => void;
  visible: boolean;
  onLeave: () => void;
  onClose: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { id, owner, people, failed, agents } = props.member;
  const { visible, onChanged } = props;
  // Nobody tells the others when a person comes or leaves, so ask on opening too.
  useEffect(() => {
    if (visible) onChanged();
  }, [visible, onChanged]);
  const change = useAct(() => onChanged(!agents), onChanged);
  return (
    <Sheet visible={props.visible} title={S.member.people} onClose={props.onClose} testID="people-sheet">
      <Text style={[styles.all, { color: colors.text2 }]}>{S.member.all}</Text>
      {visible ? <PeopleRows owner={owner} people={people ?? []} client={client} /> : null}
      {failed ? (
        <>
          <LiveText style={[styles.note, { color: colors.danger }]}>{errorText(failed)}</LiveText>
          <LinkButton inset label="Try again" onPress={() => onChanged()} />
        </>
      ) : people ? null : (
        <LiveText quiet style={[styles.note, { color: colors.muted }]}>
          Loading…
        </LiveText>
      )}
      {agents !== undefined ? (
        <CellGroup style={styles.leave}>
          <SwitchCell
            title={S.member.agentSwitch}
            sub={S.member.agentHint}
            value={agents}
            disabled={change.busy}
            onChange={(on) => void change.run(() => client.call("member-agents-set", { params: { id }, body: { on } }))}
          />
        </CellGroup>
      ) : null}
      {change.error ? <LiveText style={[styles.note, { color: colors.danger }]}>{change.error}</LiveText> : null}
      <CellGroup style={styles.leave}>
        <SheetItem label={leaveWords.action} danger testID="people-leave" onPress={props.onLeave} />
      </CellGroup>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  all: { fontFamily: MONO, fontSize: 14, lineHeight: 20, paddingHorizontal: 8, paddingBottom: 12 },
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 16, paddingTop: 8 },
  leave: { marginTop: 12 },
});
