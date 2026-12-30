/** One computer: its eight words to compare, and Block, Allow again and Remove. */
import { useState, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import type { KeyComputer as Computer, KeyComputers } from "@cadenza/app-state/keys/computers";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { Text } from "../../ui/Text";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { CommandText } from "./CommandText";
import { EightWords } from "./EightWords";
import { KeyBox } from "./KeyBox";
import { KeyHead } from "./KeyHead";
import { IconLine, Plain } from "./KeyLines";

const words = agentKeys.computers;

type Step = "page" | "compare" | "remove";

/** computer: none when the list has it no more. gone: what shows then. */
export function KeyComputer(props: {
  computer?: Computer;
  gone: ReactNode;
  list: KeyComputers;
  busy: boolean;
  compare: boolean;
  onDone: () => void;
}) {
  const { computer: now, list, busy } = props;
  const [step, setStep] = useState<Step>(props.compare ? "compare" : "page");
  const compares = !!now?.words.length && step !== "remove" && (now.state === "new" || step === "compare");
  // The words stay the ones the person began to compare, whatever the server says meanwhile, also that the computer is
  // gone: those are what is kept.
  const [begun, setBegun] = useState<Computer>();
  if (compares && !begun) setBegun(now);
  const c = begun ?? now;
  const shown = begun || compares ? "compare" : step === "remove" ? "remove" : "page";
  // One button stands where another was: the second tap of a double tap must not press it.
  const opening = useOpeningTap(`${shown}/${c?.state}`);
  if (!c) return props.gone;
  const button = (title: string, onPress: () => void, kind?: "primary" | "danger") => (
    <Button key={title} title={title} kind={kind} grow onPress={onPress} disabled={busy} />
  );
  const remove = button(words.remove, () => setStep("remove"));
  const act = async (work: Promise<void>, done?: () => void) => {
    await work;
    if (list.getState().failed === undefined) done?.();
  };
  const page = (above: string, below: string, rest: ReactNode, buttons: ReactNode, after?: string) => (
    <View {...opening} testID="key-computer" style={styles.page}>
      <KeyHead above={above} name={c.name} below={below} />
      {rest}
      <View style={styles.buttons}>{buttons}</View>
      {after ? <Plain>{after}</Plain> : null}
    </View>
  );
  if (shown === "remove")
    return page(
      words.sure,
      words.sureText,
      null,
      <>
        {button(words.keep, () => setStep("page"))}
        {button(words.remove, () => void act(list.remove(c), props.onDone), "danger")}
      </>,
    );
  const { above, below } = words.state[c.state];
  if (shown === "compare") {
    const compared = () => {
      setBegun(undefined);
      setStep("page");
    };
    const match = () =>
      void act(list.match(c), () => {
        compared();
        if (props.compare) props.onDone();
      });
    const heading = c.state === "new" ? above : words.compareOf;
    return page(
      heading,
      c.state === "new" ? below : "",
      <Compare computer={c} />,
      <>
        {button(words.differ, () => void act(list.nomatch(c), compared))}
        {button(c.state === "allowed" || c.state === "blocked" ? words.match : words.matchAllow, match, "primary")}
      </>,
    );
  }
  const compare = (title: string) => button(title, () => setStep("compare"), "primary");
  if (!c.words.length) return page(above, "", <Plain strong>{c.why === "update" ? words.update : words.unchecked}</Plain>, remove);
  if (c.state === "nomatch")
    return page(
      above,
      below,
      <Plain>{words.really}</Plain>,
      <>
        {remove}
        {button(words.compareAgain, () => setStep("compare"))}
      </>,
    );
  const first = c.compared ? null : (
    <>
      {c.changed ? <Message kind="error">{agentKeys.veiled.changed(c.name)}</Message> : <Plain strong>{agentKeys.veiled.first}</Plain>}
      <View style={styles.buttons}>{compare(agentKeys.veiled.compare)}</View>
    </>
  );
  if (c.state === "blocked")
    return page(
      above,
      below,
      first,
      <>
        {remove}
        {c.compared ? button(words.allowAgain, () => void act(list.allowAgain(c))) : null}
      </>,
    );
  return page(
    above,
    below,
    first,
    <>
      {button(words.block, () => void act(list.block(c)))}
      {remove}
    </>,
    words.both,
  );
}

/** The words, and how to see them on the computer itself. They come from who the computer says it is, not from the server. */
function Compare({ computer: c }: { computer: Computer }) {
  const { colors } = useTheme();
  return (
    <>
      <KeyBox kind="once" label={words.own(c.name)}>
        <CommandText command={words.status} />
      </KeyBox>
      <View style={styles.words}>
        <Text accessibilityRole="header" style={[styles.heading, { color: colors.text }]}>
          {words.same}
        </Text>
        <EightWords words={c.words} />
        <Plain>{words.once}</Plain>
      </View>
      <IconLine icon="eye">{words.different}</IconLine>
      {c.state === "allowed" ? <Plain strong>{words.beforeDiffer(c.name)}</Plain> : null}
    </>
  );
}

const styles = StyleSheet.create({
  page: { gap: 16 },
  buttons: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  words: { gap: 8 },
  heading: { fontFamily: MONO, fontSize: 15, lineHeight: 22, fontWeight: "600" },
});
