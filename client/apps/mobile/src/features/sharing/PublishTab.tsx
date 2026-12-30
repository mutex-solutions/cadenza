/**
 * Share → Publish: a page anybody can open. With an active page it is about the newest one; without one the first press
 * makes it. Another page is only made from the list of pages.
 */
import { StyleSheet, View } from "react-native";
import {
  choicesLine,
  copyWaitLine,
  endLine,
  holdsLine,
  HOST_GONE,
  inForceLine,
  limitLine,
  OLD_HOST,
  pagePlace,
  pagesCount,
  pageState,
  publicPages,
  sendLabel,
  TELL_PEOPLE,
  tellPeople,
  type PageChoices,
  type PageConnections,
  type PublishPlace,
  type PeopleList,
  type Publisher,
  type SendResult,
  type ShareRow,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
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
import { SeenAs } from "../names/SeenAs";
import { useSendLine } from "./useSendLine";
import { ConnectDest } from "./ConnectDest";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { versionWords, type GiveProps } from "./give";
import { HostCanError } from "./HostCanError";
import { Lately } from "./Lately";
import { PagePlaces } from "./PagePlaces";
import { PeopleToReach } from "./PeopleToReach";
import { SendRoom } from "./SendRoom";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";
import { useHostCan } from "./useHostCan";
import { usePeopleSend } from "./usePeopleSend";

export interface PublishProps extends GiveProps {
  people: PeopleList;
  connections: PageConnections;
  publisher: Publisher;
  choices: PageChoices;
  places: PublishPlace[];
  /** The one a new page goes to; none when that one is gone. */
  place: PublishPlace | undefined;
  onPlace: (p: PublishPlace) => void;
  /** Where the page is, or will be. */
  at?: { name: string; address: string; here?: boolean };
  connect: (ShareRow & { kind: "connect" })[];
  onConnected: () => void;
  /** Change what holds for the page to come. */
  onChoose: () => void;
  pollMs: number;
}

export function PublishTab(
  props: PublishProps & {
    touching: boolean;
    /** The page this is about; none yet, or another one is wanted. */
    inForce?: SentCopy;
    onMade: (page: SentCopy) => void;
    /** A press that made the page has done all it was for: the link is copied, or everybody was told. */
    onFinished?: (page: SentCopy) => void;
    /** The page in force ended since it was drawn. */
    onEnded: () => void;
    /** Change the page in force. */
    onChangePage?: (id: string) => void;
    /** To the list of pages; missing where this is a step of it. */
    onPages?: () => void;
  },
) {
  const { colors } = useTheme();
  const { client } = useApp();
  const beginCopy = useBeginCopy();
  // A page whose answer got lost may be there: it is read again after a failure too.
  const act = useAct(props.onChanged, props.onChanged);
  const { data, places, place, version, latest, people, onPages, at, inForce: page } = props;
  const host = useHostCan(page ? page.host_id : place?.hostId, at?.here);
  const { can } = host;
  // An end only where it holds: a server that can't end a page would leave it open.
  const choices = can?.setPages === false ? { ...props.choices, days: 0 as const } : props.choices;
  const publish = async () => {
    const it = await props.publisher.publish(props.id, choices, version, latest);
    props.onMade(it);
    return it;
  };
  // The phone slept through the page's end: it is drawn again, and the next press is for what is there then.
  const over = () => {
    if (!page || pageState(page) === "active") return false;
    props.onEnded();
    return true;
  };
  const copy = async () => {
    if (over()) return;
    const copyLink = beginCopy();
    const it = page ?? (await publish());
    if (it.link) await copyLink(it.link, page ? undefined : "Published. Link copied");
    props.onFinished?.(it);
  };
  const tells = data.give && !!can?.tell;
  // This source has a row of its own once it holds a page; the people and your @name on it are the ones from here.
  const destination = (page ? page.host_id : place?.hostId) ?? "";
  const hostId = at?.here ? "" : destination;
  const { line, reserve } = useSendLine(hostId, !tells, props.touching, !!data.give && !!hostId && !can);
  const tell = usePeopleSend(
    people,
    async () => {
      if (!line || over()) return undefined;
      let done: SendResult | undefined;
      let on = page;
      await act.run(
        async () =>
          (done = await tellPeople(client, people, {
            page: async () => (on ??= await publish()).id,
            hostId,
            line,
            current: props.connections.current(destination),
          })),
      );
      // Whoever was not reached is still in the field, to try again for this page.
      if (on && done?.sent.length && !done.failed.length) props.onFinished?.(on);
      return done;
    },
    props.onChanged,
  );
  const opening = useOpeningTap(page?.id);
  const pages = publicPages(data.copies);
  const list =
    onPages && pages.active.length + pages.shut.length > 0 ? (
      <CellGroup>
        <Cell title="Public pages" sub={pagesCount(pages)} chevron onPress={onPages} testID="public-pages" />
      </CellGroup>
    ) : null;
  const several = places.length > 1;
  const words = page
    ? {
        line: endLine(page.ends_at),
        more: holdsLine({ place: several ? pagePlace(page, props.here, data.hosts).name : "", sync: page.sync === "auto" }),
      }
    : place && choicesLine(choices, several ? place : undefined);
  if (!words) {
    return places.length ? (
      <>
        <Note tone="error">{HOST_GONE}</Note>
        <PagePlaces places={places} place={undefined} onPlace={props.onPlace} />
        {list}
      </>
    ) : (
      <>
        {props.connect.map((r) => (
          <ConnectDest key={r.hosted ? "hosted" : "another"} row={r} onConnected={props.onConnected} pollMs={props.pollMs} />
        ))}
        {list}
      </>
    );
  }
  const busy = act.busy || tell.busy;
  const limit = tells ? limitLine(people, at?.here ? "" : (at?.address ?? ""), data.left) : "";
  // A page that follows a note takes new text once it was quiet for a while.
  const waits = page?.sync === "auto" && copyWaitLine(page).updateNow;
  return (
    <>
      {page ? (
        <CellGroup>
          <Cell
            title={`Version ${page.version} is public`}
            sub={inForceLine(page)}
            right={
              page.behind > 0 || waits ? (
                <Button
                  title="Update"
                  kind="primary"
                  size="small"
                  disabled={busy}
                  accessibilityLabel={`Update the page to version ${page.version + page.behind}`}
                  onPress={() => void act.run(() => client.call("copy-update", { params: { id: page.id } }))}
                  testID="page-update"
                />
              ) : null
            }
          />
        </CellGroup>
      ) : (
        <Text testID="publish-hint" style={[styles.line, { color: colors.text2 }]}>
          {`Anyone with the link can view ${versionWords(version, latest)} without signing in.`}
        </Text>
      )}
      <SendRoom keep={reserve && "field"}>
        {tells ? (
          <PeopleToReach
            people={people}
            label={S.names.tell}
            empty={TELL_PEOPLE}
            hosts={data.hosts}
            hostId={hostId}
            server={several ? at?.name : undefined}
            on={at?.here ? undefined : at?.name}
            line={line}
            onSubmit={() => void tell.send()}
          >
            {props.here.mode === "public" && at?.here ? <Lately people={people} /> : null}
          </PeopleToReach>
        ) : null}
      </SendRoom>
      {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
      <CellGroup>
        <Cell
          title={words.line}
          sub={words.more}
          right={
            <LinkButton
              label="Change"
              disabled={busy}
              accessibilityLabel={`Change: ${words.line}, ${words.more}`}
              onPress={() => (page ? props.onChangePage?.(page.id) : props.onChoose())}
              testID="page-change"
            />
          }
        />
      </CellGroup>
      <SendRoom line={line} keep={reserve && (tells ? "sender" : "senderAndButton")}>
        {can?.setPages === false ? <Note>{OLD_HOST}</Note> : null}
        <HostCanError of={host} />
        {tells ? <SeenAs line={line} where="send" busy={tell.busy} /> : null}
      </SendRoom>
      <View testID="page-buttons" {...opening} style={styles.buttons}>
        {tells ? (
          <Button
            title={page ? sendLabel(people.count()) : "Publish and send"}
            kind="primary"
            busy={tell.busy}
            disabled={tell.empty || busy}
            onPress={() => void tell.send()}
            testID="page-tell"
          />
        ) : null}
        <Button
          title={page ? "Copy link" : "Publish and copy link"}
          kind={tells ? "secondary" : "primary"}
          busy={act.busy && !tell.busy}
          disabled={tell.busy}
          onPress={() => void act.run(copy)}
          testID="page-copy"
        />
      </View>
      {act.error || tell.failed ? (
        <Note tone="error" testID="publish-error">
          {act.error || tell.failed}
        </Note>
      ) : null}
      {list}
    </>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  // One under the other, with a page and without: a press that publishes leaves its button where it was.
  buttons: { gap: 10 },
});
