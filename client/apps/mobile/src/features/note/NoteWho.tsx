// The line under a note's title that always says who can read it: the widest first, a public link before any agent,
// and for a link that follows the note, when it takes the new text.
import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { accessLine, copyWaitLine, invitedTo, newestOnly, newNoteLine, noteWords, pageState } from "@cadenza/app-state";
import type { Client, SyncEngine } from "@cadenza/app-transport";
import type { ArtifactAccess, SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { signOf } from "../../ui/signOf";
import { Text } from "../../ui/Text";
import { useAct } from "../sharing/useAct";

/** A page that is switched off or ended is not published now. */
const OPEN = new Set(["active", "unconfirmed"]);

interface Place {
  client: Client;
  sync: SyncEngine;
}

/** A note's access and its public link, read again when either may have changed. */
function useWho({ client, sync }: Place, artifactId: string) {
  const [access, setAccess] = useState<ArtifactAccess>();
  const [link, setLink] = useState<SentCopy>();
  const [ask] = useState(newestOnly);
  const loadAccess = useCallback(() => {
    const newest = ask("access");
    void client.call("artifact-access", { params: { id: artifactId } }).then(
      (next) => {
        if (newest()) setAccess(next);
      },
      () => undefined,
    );
  }, [client, artifactId, ask]);
  const loadLink = useCallback(() => {
    const newest = ask("link");
    void client.call("artifact-copies", { params: { id: artifactId } }).then(
      ({ copies }) => {
        if (!newest()) return;
        const open = copies.filter((c) => c.audience === "public" && c.state !== "removed" && OPEN.has(pageState(c)));
        setLink(open.find((c) => c.sync === "auto") ?? open[0]);
      },
      () => undefined,
    );
  }, [client, artifactId, ask]);
  useEffect(() => {
    loadAccess();
    loadLink();
    return sync.onChange((e) => {
      const mine = !e || e.thread === artifactId;
      if (mine || e.kind === "access.level") loadAccess();
      // A link's wait moves with every save.
      if (mine || e.kind.startsWith("copy.")) loadLink();
    });
  }, [sync, artifactId, loadAccess, loadLink]);
  return { access, link, loadLink };
}

interface Readers {
  onAgents: (line: string | undefined) => void;
  /** How many can open it, and the list that also has who is only invited. */
  people: { count?: number; roster?: Parameters<typeof invitedTo>[0] };
  failed?: boolean;
  onOpen: () => void;
  /** Pressed on a new note, which has no access of its own yet. */
  onFirst?: () => void;
}

/** A source can fail before an existing note opens. Only a new or local note is private by construction. */
export function NoteWho(props: Readers & { place?: Place; artifactId?: string; opening: boolean; startsOnlyYou?: boolean }) {
  const { colors } = useTheme();
  if (props.place && props.artifactId) return <Kept {...props} place={props.place} artifactId={props.artifactId} />;
  if (props.opening) {
    return (
      <Text testID="note-who" style={[styles.text, { color: colors.muted }]}>
        {unknownReaders(props.failed)}
      </Text>
    );
  }
  return <New {...props} />;
}

/** A note without a version: what will be true of it. */
function New({ place, onFirst, startsOnlyYou = true }: { place?: Place; onFirst?: () => void; startsOnlyYou?: boolean }) {
  const { colors } = useTheme();
  const [level, setLevel] = useState<number>();
  useEffect(() => {
    if (!place || startsOnlyYou) return undefined;
    let live = true;
    void place.client.call("access").then(
      (a) => live && setLevel(a.level),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [place, startsOnlyYou]);
  const line = newNoteLine(startsOnlyYou, level);
  return (
    <View style={styles.signed}>
      <Icon name={signOf(line)} size={16} color={colors.muted} />
      {place && onFirst ? (
        <LinkButton shrink label={line} onPress={onFirst} testID="note-who" />
      ) : (
        <Text testID="note-who" style={[styles.text, { color: colors.muted }]}>
          {line}
        </Text>
      )}
    </View>
  );
}

const unknownReaders = (failed?: boolean) => (failed ? S.member.checkFailed : "…");

function Kept({ people, failed, onAgents, place, artifactId, onOpen }: Readers & { place: Place; artifactId: string }) {
  const { colors } = useTheme();
  const { access, link, loadLink } = useWho(place, artifactId);
  useEffect(() => onAgents(access && accessLine(access)), [access, onAgents]);
  const update = useAct(loadLink);
  const wait = link?.sync === "auto" ? copyWaitLine(link) : undefined;
  const accessText = access || link ? accessLine(access, { publicLink: !!link }) : undefined;
  let label = accessText ? S.member.withPeople(accessText, people.count, invitedTo(people.roster)) : "…";
  if (accessText === noteWords.onlyYou && people.count === undefined) label = unknownReaders(failed);
  return (
    <View style={styles.kept}>
      <View style={styles.signed}>
        {accessText && !link && label !== unknownReaders(failed) ? <Icon name={signOf(accessText)} size={16} color={colors.muted} /> : null}
        <LinkButton shrink label={label} onPress={onOpen} testID="note-who" />
      </View>
      {wait && link ? (
        <View style={styles.wait}>
          <Note testID="note-link">{wait.text}</Note>
          {wait.updateNow ? (
            <LinkButton
              label="Update now"
              disabled={update.busy}
              onPress={() => void update.run(() => place.client.call("copy-update", { params: { id: link.id } }))}
              testID="note-update-link"
            />
          ) : null}
        </View>
      ) : null}
      {update.error ? <Note tone="error">{update.error}</Note> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  text: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  kept: { flexShrink: 1 },
  signed: { flexDirection: "row", alignItems: "center", gap: 6, flexShrink: 1 },
  wait: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 16 },
});
