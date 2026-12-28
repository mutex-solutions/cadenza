/**
 * Settings → Sharing: your @name on this source, the one kept for you, or the ones you had, and Change. A server from before
 * @names gets the same field under its old words.
 */
import { useState, useSyncExternalStore } from "react";
import { StyleSheet } from "react-native";
import { dayOf, keptName, knowsNames, NameChoice } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { NameField } from "./NameField";

const T = S.names;
const D = T.dialog;

/** How your own name is told to you: live, kept, taken away, or as a server from before @names says it. */
function standing(p: PeopleSettings, server: string): string {
  if (!knowsNames(p)) return S.people.handleHint(p.handle);
  if (p.handle) return T.on(p.handle, server);
  const kept = keptName(p);
  return p.handle_taken ? T.taken(p.handle_taken, kept) : T.kept(kept);
}

/**
 * Opened by the row "@name". A live name that can change now, with none kept from before, leads straight to Change; anything
 * else is told first.
 */
export function YourName(props: {
  visible: boolean;
  onClose: () => void;
  people: PeopleSettings;
  error: string;
  onSaved: (p: PeopleSettings) => void;
  onTakeBack: (name: string) => void;
}) {
  const { serverUrl } = useApp();
  const { people } = props;
  const [pressed, setChanging] = useState(false);
  const known = knowsNames(people);
  const title = known ? T.title : "Your @name";
  const waits = people.handle_change_at;
  const old = people.old_handles ?? [];
  const changing = pressed || !known || (!!people.handle && !waits && !old.length);
  const close = () => {
    setChanging(false);
    props.onClose();
  };
  if (!props.visible) return null;
  if (changing) return <ChangeName people={people} title={title} onClose={close} onSaved={props.onSaved} />;
  return (
    <SettingSheet visible title={S.phoneSettings.atName} onClose={close} testID="your-name">
      <CellGroup>
        <Cell title={standing(people, new URL(serverUrl).host)} />
        {old.map((o) => (
          <Cell
            key={o.handle}
            title={`@${o.handle}`}
            sub={T.keptUntil(dayOf(o.until))}
            right={
              // Taking it back is a change too, so it waits as one.
              waits ? undefined : (
                <LinkButton
                  label={T.takeBack}
                  accessibilityLabel={`${T.takeBack}: @${o.handle}`}
                  onPress={() => props.onTakeBack(o.handle)}
                />
              )
            }
          />
        ))}
        {waits ? null : <SettingRow title={T.change} chevron onPress={() => setChanging(true)} testID="your-name-change" />}
      </CellGroup>
      {waits ? <Note>{T.changeAt(dayOf(waits))}</Note> : null}
      {props.error ? <Note tone="error">{props.error}</Note> : null}
    </SettingSheet>
  );
}

/** The Change sheet says what a change does before it happens; the first choice changes nothing for anybody. */
function ChangeName(props: { people: PeopleSettings; title: string; onClose: () => void; onSaved: (p: PeopleSettings) => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { people } = props;
  const [choice] = useState(() => new NameChoice(client, people, people.handle || keptName(people)));
  const state = useSyncExternalStore(choice.subscribe, choice.getState);
  const known = knowsNames(people);
  const change = !!people.handle;
  const words = !known ? [] : change ? [D.old(people.handle)] : [D.first];
  const save = async () => {
    const saved = await choice.save();
    if (!saved) return;
    props.onSaved(saved);
    // Chosen elsewhere meanwhile: the sheet says so, and what changing that one would do.
    if (choice.getState().done) props.onClose();
  };
  return (
    <SettingSheet
      visible
      title={!known ? props.title : change ? D.title : D.firstTitle}
      close={S.phoneSettings.cancel}
      onClose={props.onClose}
      testID="change-name-sheet"
      act={
        <Button
          testID="change-name-save"
          title={!known ? "Save" : change ? D.save : D.firstSave}
          kind="primary"
          busy={state.busy}
          disabled={!state.typed.trim() || state.typed === people.handle}
          onPress={() => void save()}
        />
      }
    >
      <NameField
        label={!known ? props.title : change ? D.label : T.label}
        typed={state.typed}
        refusal={state}
        disabled={state.busy}
        onType={(t) => choice.type(t)}
        onPick={(n) => choice.pick(n)}
        onSubmit={() => void save()}
      />
      {state.unsaved ? <Note tone="error">{state.unsaved}</Note> : null}
      {words.map((w) => (
        <Text key={w} style={[styles.hint, { color: colors.text2 }]}>
          {w}
        </Text>
      ))}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
