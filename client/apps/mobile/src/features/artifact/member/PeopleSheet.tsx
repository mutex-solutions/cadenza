import { useEffect } from "react";
import { StyleSheet } from "react-native";
import { leaveWords, personLabel } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../../theme";
import { SwitchCell } from "../../../ui/SwitchCell";
import { useAct } from "../../sharing/useAct";
import { errorText, useApp } from "../../../context";
import { Cell } from "../../../ui/Cell";
import { CellGroup } from "../../../ui/CellGroup";
import { Sheet } from "../../../ui/Sheet";
import { SheetItem } from "../../../ui/SheetItem";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";
import { useLargeText } from "../../../ui/useLargeText";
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
  const large = useLargeText();
  const { client } = useApp();
  const { id, owner, people, failed, agents } = props.member;
  const { visible, onChanged } = props;
  // Nobody tells the others when a person comes or leaves, so ask on opening too.
  useEffect(() => {
    if (visible) onChanged();
  }, [visible, onChanged]);
  const change = useAct(() => onChanged(!agents), onChanged);
  const row = (key: string, p: { name: string; handle: string; server?: string }, what: string) => (
    <Cell
      key={key}
      title={personLabel({ id: "", server: "this server", ...p })}
      sub={
        <>
          {p.name && p.handle ? (
            <Text numberOfLines={1} style={[styles.what, { color: colors.muted }]}>
              @{p.handle}
            </Text>
          ) : null}
          {large ? <Text style={[styles.what, { color: colors.muted }]}>{what}</Text> : null}
        </>
      }
      right={
        // Broken in two, a 2x Android screen cut the second word off.
        large ? undefined : (
          <Text numberOfLines={1} style={[styles.what, { color: colors.muted }]}>
            {what}
          </Text>
        )
      }
    />
  );
  return (
    <Sheet visible={props.visible} title={S.member.people} onClose={props.onClose} testID="people-sheet">
      <Text style={[styles.all, { color: colors.text2 }]}>{S.member.all}</Text>
      <CellGroup>
        {row("owner", owner, S.member.owner)}
        {people?.map((p, n) => p.person && row(`${n}`, p.person, p.role === "edit" ? S.member.edit : S.member.view))}
      </CellGroup>
      {failed ? (
        <LiveText style={[styles.note, { color: colors.danger }]}>{errorText(failed)}</LiveText>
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
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 8, paddingTop: 8 },
  what: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  leave: { marginTop: 12 },
});
