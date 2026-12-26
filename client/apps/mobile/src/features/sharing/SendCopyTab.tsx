/** Share → Send a copy: to people, by @handle or email. Where it goes through shows only with a choice. */
import { useState } from "react";
import { StyleSheet } from "react-native";
import { copiesSentCount, limitLine, personCopies, sendCopies, sendLabel, sendVia, viaChoice, type PeopleList } from "@cadenza/app-state";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import type { GiveProps } from "./give";
import { Lately } from "./Lately";
import { PeopleField } from "./PeopleField";
import { usePeopleSend } from "./usePeopleSend";

export function SendCopyTab(props: GiveProps & { people: PeopleList; onCopies: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { id, here, data, version, latest, people } = props;
  const [chosen, setHostId] = useState("");
  const via = sendVia(here, data.hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const { busy, empty, failed, send } = usePeopleSend(people, () => sendCopies(client, people, { id, hostId, version }), props.onChanged);
  const limit = limitLine(people, hostId, data.left);
  const sent = personCopies(data.copies);
  const shown = version ?? latest;
  return (
    <>
      <Text testID="share-version" style={[styles.line, { color: colors.text2 }]}>
        {`A private copy of ${shown ? `version ${shown}` : "the newest version"}, as it is now. It does not change when you write on.`}
      </Text>
      <PeopleField people={people} label="@handle or email" onSubmit={() => void send()} />
      {!hostId && here.mode === "public" ? <Lately people={people} /> : null}
      {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        {/* One place is nothing to choose, but whoever sends should know where the copy goes. */}
        {pick && via.length === 1 && via[0] ? `Sent through ${via[0].label}. ` : ""}
        Someone new sees who sends it and what kind of thing it is, and accepts it first.
      </Text>
      {via.length > 1 ? <Segmented label="Via" options={via} value={hostId} onChange={setHostId} testID="share-via" /> : null}
      <Button
        title={sendLabel(people.count())}
        kind="primary"
        busy={busy}
        disabled={empty}
        onPress={() => void send()}
        testID="share-send"
      />
      {failed ? (
        <Note tone="error" testID="share-error">
          {failed}
        </Note>
      ) : null}
      {sent.length ? (
        <CellGroup>
          <Cell title="Copies sent" sub={copiesSentCount(sent)} chevron onPress={props.onCopies} testID="copies-sent" />
        </CellGroup>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
