/** Share → Send a copy: to people, by @name or email. Where it goes through shows only with a choice. */
import { StyleSheet } from "react-native";
import {
  copiesSentCount,
  copiesTitle,
  HOST_GONE,
  nobodyToSend,
  hasEmails,
  openInviteLine,
  personCopies,
  sendCopies,
  sendLabel,
  accountFirstLine,
  limitLine,
  type PeopleList,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { SeenAs } from "../names/SeenAs";
import { useSendLine } from "./useSendLine";
import { Alone, type AloneProps } from "./Alone";
import { versionWords, type GiveProps } from "./give";
import { HostCanError } from "./HostCanError";
import { Lately } from "./Lately";
import { PeopleToReach } from "./PeopleToReach";
import { SendRoom } from "./SendRoom";
import { useHostCan } from "./useHostCan";
import { usePeopleSend } from "./usePeopleSend";
import type { ViaNow } from "./useVia";

export function SendCopyTab(
  props: GiveProps & { touching: boolean; people: PeopleList; via: ViaNow; onCopies: () => void } & Pick<
      AloneProps,
      "onConnected" | "pollMs"
    >,
) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { id, here, data, version, latest, people, via } = props;
  const { hostId } = via;
  // An email address can become an invite, so it waits for what the other server does with those.
  const host = useHostCan(via.gone || !hostId ? undefined : hostId);
  const invites = !!hostId && hasEmails(people);
  const waits = () => via.gone || (!!hostId && !host.can && hasEmails(people));
  const { line, reserve } = useSendLine(hostId, via.gone, props.touching);
  const { busy, empty, failed, send } = usePeopleSend(
    people,
    async () =>
      waits() || !line ? undefined : sendCopies(client, people, { id, hostId, chosen: via.chosen, current: via.current, version, line }),
    props.onChanged,
  );
  const limits = [limitLine(people, hostId, data.left), invites && host.can && !host.can.matchEmail && openInviteLine(via.name)];
  const hint = accountFirstLine(people, hostId, data);
  const limit = limits.filter(Boolean).join(" ");
  const sent = personCopies(data.copies);
  const out = sent.length ? (
    <CellGroup>
      <Cell title={copiesTitle(sent)} sub={copiesSentCount(sent)} chevron onPress={props.onCopies} testID="copies-sent" />
    </CellGroup>
  ) : null;
  // A server that was chosen and is gone says so in the form.
  if (nobodyToSend(here, data.hosts) && !(via.gone && via.chosen)) {
    return (
      <>
        <Alone here={here} hosts={data.hosts} onConnected={props.onConnected} pollMs={props.pollMs} />
        {out}
      </>
    );
  }
  return (
    <>
      <Text testID="share-version" style={[styles.line, { color: colors.text2 }]}>
        {`They get a read-only copy of ${versionWords(version, latest)}. Later changes aren't sent automatically.`}
      </Text>
      <PeopleToReach
        people={people}
        label={S.names.recipient}
        hosts={data.hosts}
        hostId={hostId}
        server={via.pick ? via.name : undefined}
        on={hostId ? via.name : undefined}
        line={line}
        onSubmit={() => void send()}
      >
        {!hostId && here.mode === "public" ? <Lately people={people} /> : null}
      </PeopleToReach>
      {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
      {hint ? <LiveText style={[styles.small, { color: colors.muted }]}>{hint}</LiveText> : null}
      <Text style={[styles.small, { color: colors.muted }]}>
        {/* One place is nothing to choose, but whoever sends should know where the copy goes. */}
        {via.pick && via.options.length === 1 && !via.gone ? `Via ${via.name}. ` : ""}
        {S.shareOriginal.accept}
      </Text>
      {via.options.length > 1 || via.gone ? (
        <Segmented label="Via" options={via.options} value={via.gone ? "gone" : hostId} onChange={via.setHostId} testID="share-via" />
      ) : null}
      {via.gone ? <Note tone="error">{HOST_GONE}</Note> : null}
      {invites ? <HostCanError of={host} /> : null}
      <SendRoom line={line} keep={reserve && "sender"}>
        <SeenAs line={line} where="send" busy={busy} />
      </SendRoom>
      <Button
        title={sendLabel(people.count())}
        kind="primary"
        busy={busy}
        disabled={empty || waits()}
        onPress={() => void send()}
        testID="share-send"
      />
      {failed ? (
        <Note tone="error" testID="share-error">
          {failed}
        </Note>
      ) : null}
      {out}
    </>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
