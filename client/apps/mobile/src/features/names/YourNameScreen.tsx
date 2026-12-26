/**
 * The end of a sign-up: the @name made for the new account. The person is signed in already, so every way out leads on:
 * Continue, Not now, Back, closing the app, no connection. The server shows it once.
 */
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { madeFrom, NameChoice } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { StepScreen } from "../sources/StepScreen";
import { NameField } from "./NameField";

export function YourNameScreen(props: { people: PeopleSettings; owner: boolean; onDone: () => void }) {
  const { colors } = useTheme();
  const { client, serverUrl } = useApp();
  const { people, onDone } = props;
  const [choice] = useState(() => new NameChoice(client, people));
  const state = useSyncExternalStore(choice.subscribe, choice.getState);
  // With the answer lost it may be saved.
  const couldnt = state.unsure ? "" : S.names.couldntSave;
  const told = useRef(false);
  useEffect(() => {
    if (told.current) return;
    told.current = true;
    // One that doesn't arrive only means that the next new sign-in shows the screen again.
    client.call("people-set", { body: { handle_seen: true } }).catch(() => undefined);
  }, [client]);
  // Only while the screen is there: a name saved after the person went on moves nothing.
  const done = useRef(onDone);
  done.current = onDone;
  useEffect(() => {
    if (state.done) done.current();
  }, [state.done]);
  return (
    <StepScreen title={S.names.title} onBack={onDone}>
      <Text style={[styles.small, { color: colors.muted }]}>{new URL(serverUrl).host}</Text>
      <Text style={[styles.intro, { color: colors.text2 }]}>{props.owner ? S.names.introOwner : S.names.intro}</Text>
      <NameField
        label={S.names.label}
        typed={state.typed}
        refusal={state}
        disabled={state.busy}
        onType={(t) => choice.type(t)}
        onPick={(n) => choice.pick(n)}
        onSubmit={() => void choice.save()}
      />
      {state.unsaved ? (
        <View style={[styles.unsaved, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
          <LiveText accessibilityLabel={`${couldnt} ${state.unsaved}`.trim()} style={[styles.small, { color: colors.text }]}>
            {couldnt ? <Text style={styles.strong}>{couldnt} </Text> : null}
            {state.unsaved}
          </LiveText>
        </View>
      ) : state.error ? null : (
        <Text style={[styles.small, { color: colors.muted }]}>{madeFrom(people, state.typed)}</Text>
      )}
      <Button
        testID="name-continue"
        title={state.unsaved ? S.names.again : S.names.go}
        kind="primary"
        busy={state.busy}
        onPress={() => void choice.save()}
      />
      <Button testID="name-later" title={state.unsaved ? S.names.goOn : S.names.notNow} onPress={onDone} />
    </StepScreen>
  );
}

const styles = StyleSheet.create({
  intro: { fontFamily: MONO, fontSize: 14, lineHeight: 20, marginBottom: 6 },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  strong: { fontWeight: "700" },
  unsaved: { borderWidth: 1, borderRadius: 12, padding: 12 },
});
