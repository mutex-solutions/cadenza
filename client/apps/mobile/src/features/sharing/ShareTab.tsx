/** Share → Share: the artifact itself for other people, by @name or email, or by a link they accept. */
import { useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import {
  endLine,
  giveOriginal,
  firstShareWords,
  linkAddress,
  oneGiven,
  onePersonRoom,
  outCount,
  sendLabel,
  accountFirstLine,
  limitLine,
  shareChoicesLine,
  shareLinkState,
  type LinkMaker,
  type OneGiven,
  type PeopleList,
  type ShareChoices,
} from "@cadenza/app-state";
import type { ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";
import { SeenAs } from "../names/SeenAs";
import { useNameLine } from "../names/useNameLine";
import { FirstShareCard, type BeforeFirst } from "./FirstShareCard";
import type { GiveProps } from "./give";
import { Lately } from "./Lately";
import type { OriginalStep } from "./originalTrail";
import { PeopleToReach } from "./PeopleToReach";
import type { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";
import { usePeopleSend } from "./usePeopleSend";
import type { Sharing } from "./useSharing";

const words = S.shareOriginal;

/** What went out with the choices in force. */
export interface Went {
  given?: OneGiven;
  /** The link copied last. */
  link?: string;
}

export function ShareTab(
  props: GiveProps & {
    closed: string;
    of: Sharing;
    people: PeopleList;
    maker: LinkMaker;
    choices: ShareChoices;
    before: BeforeFirst;
    copying: ReturnType<typeof useAct>;
    went: Went;
    onWent: (given: OneGiven) => void;
    onLinked: (link: ShareLink) => void;
    onStep: (step: OriginalStep) => void;
    onLook: () => void;
  },
) {
  const { colors } = useTheme();
  const { client } = useApp();
  const large = useLargeText();
  const beginCopy = useBeginCopy();
  const { id, here, data, people, choices, of, onStep, before, went, copying: act } = props;
  const { sharing } = of;
  const local = here.mode === "local";
  const line = useNameLine(client, "", local);
  // Counts the people in the field again as they change.
  useSyncExternalStore(people.subscribe, people.getState);
  const giveAll = async () => {
    const done = line && (await giveOriginal(client, people, { id, choices, line }));
    const given = done && oneGiven(done);
    if (given) props.onWent(given);
    return done;
  };
  const send = usePeopleSend(people, giveAll, props.onChanged, choices.onePerson);
  if (!sharing) return of.error ? null : <Note>Loading…</Note>;
  const count = outCount(sharing, data.copies);
  const who = count ? (
    <CellGroup>
      <Cell title={words.who} sub={count} chevron onPress={() => onStep({ at: "who" })} testID="share-who-row" />
    </CellGroup>
  ) : null;
  const { closed } = props;
  if (closed) {
    return (
      <>
        <Text testID="share-closed" style={[styles.line, { color: colors.text2 }]}>
          {closed}
        </Text>
        {who}
      </>
    );
  }
  // The one copied last, while it lets people in: another press must not make a second one.
  const last = sharing.links.find((l) => l.id === went.link);
  const again = !!last && shareLinkState(last) === "active";
  const copy = () =>
    act.run(async () => {
      const copyLink = beginCopy();
      if (last && again) {
        const { address } = await linkAddress(client, last.id);
        if (address) await copyLink(address, `Link copied. ${endLine(last.ends_at)}`);
        return;
      }
      const got = await line
        ?.go((as) => props.maker.copy(id, choices, sharing.links, as.as))
        .finally(() => props.maker.unsure && props.onWent({ to: "", lost: true }));
      const address = got?.out.link.address;
      if (!got || !address) return;
      props.onLinked(got.out.link);
      await copyLink(address, `Link copied. ${endLine(got.out.link.ends_at)}`);
    });
  const holds = shareChoicesLine(choices);
  const one = choices.onePerson ? onePersonRoom(people, went.given) : undefined;
  const looking = before.isFirst && !before.first;
  const noSend = looking || act.busy || one?.send === false;
  const noCopy = looking || send.busy || one?.copy === false || (!!one && !!went.link && !again);
  const limit = limitLine(people, "", data.left);
  const hint = accountFirstLine(people, "", data);
  return (
    <>
      {before.isFirst ? (
        <FirstShareCard first={before.first} onLook={props.onLook} />
      ) : (
        <Text style={[styles.line, { color: colors.text2 }]}>{firstShareWords(undefined).all}</Text>
      )}
      <PeopleToReach
        people={people}
        label={S.names.recipient}
        hosts={data.hosts}
        hostId=""
        line={line}
        onSubmit={() => !noSend && void send.send()}
      >
        <Lately people={people} />
      </PeopleToReach>
      {one?.line ? (
        <Note tone={went.given ? "done" : "error"} testID="share-too-many">
          {one.line}
        </Note>
      ) : null}
      {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
      {hint ? <LiveText style={[styles.small, { color: colors.muted }]}>{hint}</LiveText> : null}
      <CellGroup>
        <Cell
          title={holds.line}
          sub={holds.more}
          right={
            <LinkButton
              label={words.changeTitle}
              disabled={send.busy || act.busy}
              accessibilityLabel={`${words.changeTitle}: ${holds.line}, ${holds.more}`}
              onPress={() => onStep({ at: "choices" })}
              testID="share-change"
            />
          }
        />
      </CellGroup>
      <SeenAs line={line} where="send" busy={send.busy || act.busy} />
      <View testID="share-buttons" style={[styles.buttons, !large && styles.beside]}>
        <Button
          title={sendLabel(people.count())}
          kind="primary"
          busy={send.busy}
          disabled={send.empty || noSend}
          onPress={() => void send.send()}
          style={!large && styles.half}
          testID="share-give"
        />
        <Button
          title={words.copyLink}
          busy={act.busy}
          disabled={noCopy}
          onPress={() => void copy()}
          style={!large && styles.half}
          testID="share-copy-link"
        />
      </View>
      {act.error || send.failed ? (
        <Note tone="error" testID="share-give-error">
          {act.error || send.failed}
        </Note>
      ) : null}
      {!(one && went.given?.to && !went.given.lost) && <Text style={[styles.small, { color: colors.muted }]}>{words.accept}</Text>}
      {who}
    </>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  buttons: { gap: 10 },
  beside: { flexDirection: "row" },
  half: { flex: 1 },
});
