/** One person on the artifact: what they may do, and the way to let them out. */
import {
  linkToRenew,
  personKey,
  removePersonWords,
  roleLabel,
  setSharePerson,
  sharedName,
  sharedPersonLine,
  type SharingWatch,
  type ShareRole,
} from "@cadenza/app-state";
import type { ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { StyleSheet } from "react-native";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import type { OriginalStep } from "./originalTrail";
import { useSay } from "./said";
import { useAct } from "./useAct";

const words = S.shareOriginal;
const ROLES: readonly { role: ShareRole; hint: string }[] = [
  { role: "view", hint: words.viewHint },
  { role: "edit", hint: words.editHint },
];

export function OneShared(props: {
  id: string;
  person: SharedWith;
  links: readonly ShareLink[];
  onPerson: SharingWatch["putPerson"];
  onStep: (step: OriginalStep) => void;
  onChanged: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const say = useSay();
  const { person, onChanged } = props;
  const act = useAct(onChanged, onChanged);
  const key = personKey(person);
  const line = sharedPersonLine(person, props.links);
  const last = removePersonWords(person, linkToRenew(person, props.links));
  const set = async (role: ShareRole) => {
    if (role === person.role) return;
    await act.run(async () => {
      const { with: now } = await setSharePerson(client, props.id, key, { role });
      props.onPerson(key, now ?? { ...person, role });
      say(`${sharedName(person)}: ${roleLabel(now?.role ?? role)}`);
    });
  };
  return (
    <>
      <Text style={[styles.line, { color: colors.text2 }]}>{person.person ? line : `${sharedName(person)} · ${line}`}</Text>
      <CellGroup>
        {ROLES.map(({ role, hint }) => (
          <Cell
            key={role}
            role="radio"
            title={roleLabel(role)}
            sub={hint}
            checked={person.role === role}
            disabled={act.busy}
            onPress={() => void set(role)}
            testID={`role-${role}`}
          />
        ))}
      </CellGroup>
      <CellGroup>
        <Cell
          title={last.row}
          sub={person.state === "in" ? last.line : undefined}
          tone="danger"
          chevron
          disabled={act.busy}
          onPress={() => props.onStep({ at: "remove", key })}
          testID="person-remove"
        />
      </CellGroup>
      {act.error ? (
        <Note tone="error" testID="person-error">
          {act.error}
        </Note>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({ line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 } });
