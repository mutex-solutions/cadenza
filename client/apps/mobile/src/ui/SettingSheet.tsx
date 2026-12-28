import { useEffect, useState, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../theme";
import { LiveText } from "./spoken";
import { QuietButton } from "./QuietButton";
import { Sheet } from "./Sheet";
import { Text } from "./Text";
import { useLargeText } from "./useLargeText";

const W = S.phoneSettings;

/** A sheet of the settings: its name, what scrolls, and under it Done, or what it does and Cancel. */
export function SettingSheet(props: {
  visible: boolean;
  title: string;
  onClose: () => void;
  children?: ReactNode;
  /** Done can't be pressed yet: what is typed can't be kept. */
  held?: boolean;
  /** Instead of Done: closing drops what was typed. */
  close?: string;
  /** The button that does it, above the one that closes. */
  act?: ReactNode;
  /** What the sheet shows, when it changes in place: a double tap must not press what comes there. */
  step?: string;
  testID?: string;
}) {
  return (
    <Sheet
      plain
      visible={props.visible}
      title={props.title}
      onClose={props.onClose}
      step={props.step}
      testID={props.testID}
      footer={
        <>
          {props.act}
          <QuietButton title={props.close ?? W.done} disabled={props.held} onPress={props.onClose} testID="sheet-done" />
        </>
      }
    >
      {props.children}
    </Sheet>
  );
}

/** A question about something that ends: what it does in red, beside the way back. */
export function AskSheet(props: {
  visible: boolean;
  title: string;
  /** One line under the question. */
  line?: string;
  yes: string;
  no: string;
  busy?: boolean;
  error?: string;
  onYes: () => void;
  onNo: () => void;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <Sheet
      plain
      visible={props.visible}
      title={props.title}
      onClose={() => !props.busy && props.onNo()}
      testID={props.testID ?? "ask-sheet"}
      footer={
        <Pair>
          <QuietButton grow kind="sure" title={props.yes} busy={props.busy} onPress={props.onYes} testID="ask-yes" />
          <QuietButton grow title={props.no} disabled={props.busy} onPress={props.onNo} testID="ask-no" />
        </Pair>
      }
    >
      {props.line ? <Text style={[styles.line, { color: colors.muted }]}>{props.line}</Text> : null}
      {props.error ? <LiveText style={[styles.line, { color: colors.danger }]}>{props.error}</LiveText> : null}
    </Sheet>
  );
}

/** One thing that can be taken away: its facts, and a button that asks in the same place before it does it. */
export function ThingSheet(props: {
  /** Undefined: closed. */
  name: string | undefined;
  ask: string;
  verb: string;
  busy?: boolean;
  error?: string;
  onYes: () => void;
  onClose: () => void;
  children: ReactNode;
  testID?: string;
}) {
  const { colors } = useTheme();
  const [asking, setAsking] = useState(false);
  useEffect(() => setAsking(false), [props.name]);
  const { name = "" } = props;
  return (
    <Sheet
      plain
      visible={props.name !== undefined}
      title={asking ? props.ask : name}
      titleRoom={[props.ask, name]}
      onClose={() => !props.busy && props.onClose()}
      step={String(asking)}
      testID={props.testID ?? "thing-sheet"}
      footer={
        <Pair>
          <QuietButton
            grow
            kind={asking ? "sure" : "danger"}
            title={props.verb}
            busy={props.busy}
            onPress={() => (asking ? props.onYes() : setAsking(true))}
            testID="thing-act"
          />
          <QuietButton
            grow
            title={asking ? W.keepIt : W.done}
            disabled={props.busy}
            onPress={() => (asking ? setAsking(false) : props.onClose())}
            testID="sheet-done"
          />
        </Pair>
      }
    >
      {props.children}
      {props.error ? <LiveText style={[styles.line, { color: colors.danger }]}>{props.error}</LiveText> : null}
    </Sheet>
  );
}

/** Two buttons beside each other, or under each other with large text. */
function Pair(props: { children: ReactNode }) {
  return <View style={[styles.pair, useLargeText() && styles.column]}>{props.children}</View>;
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 4 },
  pair: { flexDirection: "row", gap: 10 },
  column: { flexDirection: "column" },
});
