/**
 * Share → Publish: a page anybody can open. With an active page it is about the newest one; without one the first press
 * makes it. Another page is only made from the list of pages.
 */
import { StyleSheet, View } from "react-native";
import {
  choicesLine,
  copyWaitLine,
  endLine,
  limitLine,
  OLD_HOST,
  pagePlace,
  pagesCount,
  pageState,
  pageStateLine,
  publicPages,
  sendLabel,
  tellPeople,
  type PageChoices,
  type PublishPlace,
  type PeopleList,
  type Publisher,
  type SendResult,
  type ShareRow,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { ConnectDest } from "./ConnectDest";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { versionWords, type GiveProps } from "./give";
import { Lately } from "./Lately";
import { PeopleField } from "./PeopleField";
import { useAct } from "./useAct";
import { useCopyLink } from "./useCopyLink";
import { useHostCan } from "./useHostCan";
import { usePeopleSend } from "./usePeopleSend";

export interface PublishProps extends GiveProps {
  people: PeopleList;
  publisher: Publisher;
  choices: PageChoices;
  places: PublishPlace[];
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
    /** The page this is about; none yet, or another one is wanted. */
    inForce?: SentCopy;
    onMade: (page: SentCopy) => void;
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
  const copyLink = useCopyLink();
  // A page whose answer got lost may be there: it is read again after a failure too.
  const act = useAct(props.onChanged, props.onChanged);
  const { data, places, version, latest, people, onPages, at, inForce: page } = props;
  const place = places.find((p) => p.hostId === props.choices.hostId) ?? places[0];
  const { can } = useHostCan(page ? page.host_id : place?.hostId);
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
    const it = page ?? (await publish());
    if (it.link) await copyLink(it.link, page ? undefined : "Published. Link copied");
  };
  const tells = data.give && !!onPages && !!can?.tell;
  const tell = usePeopleSend(
    people,
    async () => {
      if (over()) return undefined;
      let done: SendResult | undefined;
      await act.run(async () => (done = await tellPeople(client, people, async () => (page ?? (await publish())).id)));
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
  const words = page
    ? {
        line: endLine(page.ends_at),
        more: `on ${pagePlace(page, props.here, data.hosts).name} · Keep up to date is ${page.sync === "auto" ? "on" : "off"}`,
      }
    : place && choicesLine(choices, place);
  if (!words) {
    return (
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
            title={`${page.name ? `“${page.name}” · version` : "Version"} ${page.version} is public`}
            sub={`${pageStateLine(page)}${page.behind > 0 ? ` You are at version ${page.version + page.behind}.` : ""}`}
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
          {`A public page of ${versionWords(version, latest)}. Anybody with the address reads it, without an account.`}
        </Text>
      )}
      {tells ? <PeopleField people={people} label="Tell people: @handle or email" tell onSubmit={() => void tell.send()} /> : null}
      {tells && props.here.mode === "public" && at?.here ? <Lately people={people} /> : null}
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
      {can?.setPages === false ? <Note>{OLD_HOST}</Note> : null}
      <View testID="page-buttons" {...opening} style={page ? styles.two : styles.under}>
        {tells ? (
          <Button
            title={page ? sendLabel(people.count()) : "Publish and send"}
            kind="primary"
            grow={!!page}
            style={page && styles.half}
            busy={tell.busy}
            disabled={tell.empty || busy}
            onPress={() => void tell.send()}
            testID="page-tell"
          />
        ) : null}
        <Button
          title={page ? "Copy link" : "Publish and copy link"}
          kind={tells ? "secondary" : "primary"}
          grow={!!page}
          style={page && styles.half}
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
  two: { flexDirection: "row", gap: 10 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  // Longer words, one under the other.
  under: { gap: 10 },
  half: { flexBasis: 0 },
});
