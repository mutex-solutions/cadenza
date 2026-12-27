/** Remove a person, and reset the link they used: in one step, for when the wrong one took a link. */
import { useState } from "react";
import { StyleSheet } from "react-native";
import { linkToRenew, personKey, removePersonWords, setSharePerson, sharedPersonLine, sharedName } from "@cadenza/app-state";
import type { ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SwitchCell } from "../../ui/SwitchCell";
import { Text } from "../../ui/Text";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";
import { useSay } from "./said";

export function RemoveShared(props: {
  id: string;
  person: SharedWith;
  links: readonly ShareLink[];
  onChanged: () => void;
  /** Back to where the person was listed. */
  onDone: () => void;
  onCancel: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const say = useSay();
  const beginCopy = useBeginCopy();
  const { person } = props;
  const link = linkToRenew(person, props.links);
  // Only a used link needs it: one for several keeps working for those who still come.
  const [renew, setRenew] = useState(!!link?.one_person);
  const act = useAct(props.onChanged, props.onChanged);
  const it = removePersonWords(person, link);
  const remove = async () => {
    const copyLink = beginCopy();
    let address: string | undefined;
    const gone = await act.run(async () => {
      const change = link && renew ? { removed: true as const, renew_link: true } : { removed: true as const };
      address = (await setSharePerson(client, props.id, personKey(person), change)).link?.address;
    });
    if (!gone) return;
    if (address) await copyLink(address, `${it.done}. New link copied`);
    else say(it.done);
    props.onDone();
  };
  return (
    <>
      <CellGroup>
        <Cell title={person.state === "in" ? sharedName(person) : it.line} sub={sharedPersonLine(person, props.links)} />
        {it.renew ? (
          <SwitchCell
            title={it.renew.title}
            sub={it.renew.line}
            value={renew}
            onChange={setRenew}
            disabled={act.busy}
            testID="person-renew"
          />
        ) : null}
      </CellGroup>
      {person.state === "in" ? <Text style={[styles.line, { color: colors.text2 }]}>{`${it.line} ${it.note}`.trim()}</Text> : null}
      {act.error ? (
        <Note tone="error" testID="person-error">
          {act.error}
        </Note>
      ) : null}
      <Button title={it.action} kind="danger" busy={act.busy} onPress={() => void remove()} testID="person-yes" />
      <Button title={S.shareOriginal.cancel} disabled={act.busy} onPress={props.onCancel} testID="person-no" />
    </>
  );
}

const styles = StyleSheet.create({ line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 } });
