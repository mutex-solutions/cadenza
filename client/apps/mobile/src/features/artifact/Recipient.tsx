/** Under an answer or comment box: which agent gets it, and the others to choose from when that one is gone. */
import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { editWords, type Recipient } from "@cadenza/app-state";
import type { ArtifactAccess, ThreadView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Chip } from "../../ui/Chip";
import { Text } from "../../ui/Text";

interface Editors {
  access?: ArtifactAccess;
  /** Asks again who can edit: after a send that was refused. */
  reload: () => void;
}

/** Who can edit the artifact on screen. */
export const EditorsContext = createContext<Editors>({ reload: () => undefined });

/** The owner alone is told which agents can edit: what somebody else sends goes to the agent that asked or made it. */
const THEIRS = {} as ArtifactAccess;

/**
 * Who can edit the artifact, followed while it is open. Asks nothing of a server that doesn't name its agents, nor
 * about somebody else's artifact (theirs).
 */
export function useEditors(view: ThreadView | undefined, theirs = false): Editors {
  const { client, sync } = useApp();
  const [access, setAccess] = useState<ArtifactAccess>();
  const id = view?.thread.id;
  const named = !!view && (view.posts.some((p) => p.made_by) || view.questions.some((q) => q.asked_by));
  const load = useRef<() => void>(() => undefined);
  useEffect(() => {
    setAccess(undefined);
    if (!id || !named) return undefined;
    let live = true;
    let asked = 0;
    load.current = () => {
      const mine = ++asked;
      client.call("artifact-access", { params: { id } }).then(
        (a) => live && mine === asked && setAccess(a),
        // Without it an answer goes to the agent that asked, and the server says if it can't.
        () => undefined,
      );
    };
    load.current();
    const stop = sync.onChange((e) => {
      if (!e || e.kind.startsWith("access.") || e.kind === "machine.changed" || e.kind === "post.added") load.current();
    });
    return () => {
      live = false;
      load.current = () => undefined;
      stop();
    };
  }, [client, sync, id, named]);
  const reload = useCallback(() => load.current(), []);
  return { access: theirs ? THEIRS : access, reload };
}

/**
 * Who gets what is written, worked out by one of the shared rules (an answer, a correction or a comment). When that
 * agent can't, nothing is sent until you pick another. A pick holds only while about stays the same: a box that stays
 * mounted passes what is written about now.
 */
export function useRecipient(rule: (access: ArtifactAccess | undefined) => Recipient | undefined, about?: unknown) {
  const { access, reload } = useContext(EditorsContext);
  // Picked for one agent that can't get it, not for the next one.
  const [picked, setPicked] = useState<{ about: unknown; insteadOf: string; id: string }>();
  const who = rule(access);
  const other = who?.choices.find((c) => picked?.about === about && picked?.insteadOf === who.line && c.session_id === picked.id);
  // The one on screen is always named, so that the server never gives it to another.
  const sessionId = who?.blocked ? other?.session_id : who?.session_id;
  return {
    line: { who, sessionId, pick: (id: string) => who && setPicked({ about, insteadOf: who.line, id }) },
    /** The session to name in the call. None on a server that doesn't name its agents. */
    sessionId,
    /** The name of the one you picked: "Codex on vm-03". */
    other: other?.label,
    blocked: !!who?.blocked && !sessionId,
    /** Asks who can edit if that isn't known, when a box opens. */
    check: () => void (access || reload()),
    /** Waits for a send. If it is refused, who can edit is asked again, so that the choices show. */
    async sent<T>(call: Promise<T>): Promise<T> {
      try {
        return await call;
      } catch (err) {
        reload();
        throw err;
      }
    },
  };
}

export function RecipientLine(props: { who: Recipient | undefined; sessionId?: string; pick: (id: string) => void }) {
  const { colors } = useTheme();
  if (!props.who) return null;
  return (
    <View testID="recipient" style={styles.box}>
      <Text style={[styles.line, { color: colors.mutedOnFill }]}>{props.who.line}</Text>
      {props.who.choices.length ? (
        <View style={styles.choices}>
          {props.who.choices.map((c) => (
            <Chip
              key={c.session_id}
              label={c.label}
              accessibilityLabel={`${editWords.sendTo} ${c.label}`}
              pressed={c.session_id === props.sessionId}
              onPress={() => props.pick(c.session_id)}
            />
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  box: { gap: 8 },
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  choices: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
});
