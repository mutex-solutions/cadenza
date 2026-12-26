// The line under a note's title that always says who can read it: the widest first, a public link before any agent,
// and for a link that follows the note, when it takes the new text.
import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { accessLine, copyWaitLine, noteWords, pageState, watchCount } from "@cadenza/app-state";
import type { Client, SyncEngine } from "@cadenza/app-transport";
import type { ArtifactAccess, SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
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
  const loadAccess = useCallback(
    () => void client.call("artifact-access", { params: { id: artifactId } }).then(setAccess, () => undefined),
    [client, artifactId],
  );
  const loadLink = useCallback(
    () =>
      void client.call("artifact-copies", { params: { id: artifactId } }).then(
        ({ copies }) => {
          const open = copies.filter((c) => c.audience === "public" && c.state !== "removed" && OPEN.has(pageState(c)));
          setLink(open.find((c) => c.sync === "auto") ?? open[0]);
        },
        () => undefined,
      ),
    [client, artifactId],
  );
  useEffect(() => {
    loadAccess();
    loadLink();
    return sync.onChange((e) => {
      const mine = !e || e.thread === artifactId;
      if (mine) loadAccess();
      // A link's wait moves with every save.
      if (mine || e.kind.startsWith("copy.")) loadLink();
    });
  }, [sync, artifactId, loadAccess, loadLink]);
  const [people, setPeople] = useState(1);
  useEffect(() => watchCount({ client, id: artifactId, onChange: sync.onChange }, setPeople), [client, sync, artifactId]);
  return { access, link, people, loadLink };
}

/** `artifactId` is missing for a note without a version, `place` for one on this phone only: both are only the person's. */
interface Actions {
  onOpen: () => void;
  onAgents: (line: string | undefined) => void;
}
export function NoteWho(props: Actions & { place?: Place; artifactId?: string }) {
  const { colors } = useTheme();
  if (props.place && props.artifactId) return <Kept {...props} place={props.place} artifactId={props.artifactId} />;
  return (
    <Text testID="note-who" style={[styles.text, { color: colors.muted }]}>
      {noteWords.onlyYou}
    </Text>
  );
}

function Kept({ place, artifactId, onOpen, onAgents }: Actions & { place: Place; artifactId: string }) {
  const { access, link, people, loadLink } = useWho(place, artifactId);
  useEffect(() => onAgents(access && accessLine(access)), [access, onAgents]);
  const update = useAct(loadLink);
  const wait = link?.sync === "auto" ? copyWaitLine(link) : undefined;
  return (
    <View style={styles.kept}>
      <LinkButton
        label={access || link ? S.member.withPeople(accessLine(access, { publicLink: !!link }), people) : "…"}
        onPress={onOpen}
        testID="note-who"
      />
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
  wait: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 16 },
});
