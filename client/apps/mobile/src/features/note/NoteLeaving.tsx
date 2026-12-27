// Leaving a note with words that neither the phone nor its source has: it stays open and says so.
import * as Clipboard from "expo-clipboard";
import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { StyleSheet, View } from "react-native";
import { askLeaving } from "@cadenza/app-state";
import { joinNote } from "@cadenza/note-editor/phone";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import type { NoteSession } from "../../lib/notes/session";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

const say = S.leaving;

export function NoteLeaving({ session, local }: { session: RefObject<NoteSession | undefined>; local: boolean }) {
  const { toast } = useShell();
  const answer = useRef<(leave: boolean) => void>(undefined);
  const [shown, show] = useState(false);
  const [still, setStill] = useState(false);
  const [busy, setBusy] = useState(false);
  const end = useCallback((leave: boolean) => {
    show(false);
    setStill(false);
    answer.current?.(leave);
    answer.current = undefined;
  }, []);

  useEffect(() => {
    const stop = askLeaving(() => {
      const safe = session.current?.safe();
      // Another way out was tried meanwhile: the last one is the one asked about.
      if (safe) answer.current?.(false);
      return safe?.then(
        (yes) =>
          yes ||
          new Promise<boolean>((done) => {
            answer.current?.(false);
            answer.current = done;
            show(true);
          }),
      );
    });
    return () => {
      stop();
      answer.current?.(false);
    };
  }, [session]);

  async function again() {
    setBusy(true);
    setStill(false);
    const safe = await (session.current?.safe() ?? true);
    setBusy(false);
    if (safe) end(true);
    else setStill(true);
  }
  function copy() {
    const state = session.current?.state;
    if (!state) return;
    const { title, body } = state.text;
    void Clipboard.setStringAsync(state.owner ? body : joinNote(title, body)).then(() => toast(S.toast.copied));
  }
  return (
    <Sheet visible={shown} title={say.title} onClose={() => end(false)} testID="note-leaving">
      <Note tone="error">{local ? say.phoneOnly : say.phone}</Note>
      {still ? <Note>{say.still}</Note> : null}
      <View style={styles.actions}>
        <Button title={say.copy} kind="primary" onPress={copy} />
        <Button title={say.again} busy={busy} onPress={() => void again()} />
        <Button title={say.leave} kind="danger" onPress={() => end(true)} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({ actions: { gap: 8, paddingTop: 12 } });
