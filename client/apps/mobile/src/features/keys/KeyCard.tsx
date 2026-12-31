/** A request that waits: who asks, for what, the fields, Give and Refuse. The rules are in @cadenza/app-state/keys/card. */
import { useEffect, useRef, useState } from "react";
import { AccessibilityInfo, StyleSheet, View, type HostInstance } from "react-native";
import * as Clipboard from "expo-clipboard";
import { choicesFor, type CardView, type RequestCard } from "@cadenza/app-state/keys/card";
import type { Duration, SignedRequest } from "@cadenza/app-state/keys/parts";
import {
  agentOf,
  asksText,
  calledOf,
  couldText,
  howText,
  isCode,
  isOneKey,
  isPasskey,
  labelOf,
  siteHost,
  staysTexts,
  titleOf,
} from "@cadenza/app-state/keys/plan";
import { choiceEnd, timeText } from "@cadenza/app-state/keys/times";
import { agentKeys, giveText } from "@cadenza/strings/agentKeys";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { Text } from "../../ui/Text";
import { useLargeText, useTextScale } from "../../ui/useLargeText";
import { moveReader } from "../../ui/useTitleFocus";
import { KeyBox } from "./KeyBox";
import { KeyClock } from "./KeyClock";
import { KeyCommand } from "./KeyCommand";
import { KeyFields, type CardField } from "./KeyFields";
import { KeyHead } from "./KeyHead";
import { AgentSays, ByLine, IconLine, oddOf } from "./KeyLines";
import { TimeChoice } from "./TimeChoice";
import { useNow } from "./useNow";

const words = agentKeys.card;

export function KeyCard(props: {
  view: CardView;
  request: SignedRequest;
  computer: string;
  card?: RequestCard;
  onComputer: () => void;
  onTight?: (tight: boolean) => void;
}) {
  const { view, request, computer, card, onTight } = props;
  const { step, pick, busy } = view;
  const title = titleOf(request);
  const late = step === "closed";
  const [open, sending] = [step === "open", step === "sending"];
  const fill = request.method === "fill";
  const passkey = isPasskey(request);
  /** With large text the first field of a page's card stands as high as it can: how it is filled is said below the fields. */
  const large = useLargeText();
  const tight = large && fill;
  const head = useRef<HostInstance>(null);
  const give = useRef<HostInstance>(null);
  useEffect(() => {
    if (!tight) return;
    onTight?.(true);
    // The title a screen reader was on is gone.
    moveReader(() => head.current);
    return () => onTight?.(false);
  }, [tight, onTight]);
  const now = useNow();
  const end = choiceEnd(request.asked, view, now);
  const scope = <Scope end={end} request={request} view={view} disabled={!open} onPick={(duration) => card?.pick(duration)} />;
  const reads = passkey ? <PasskeyLine computer={computer} /> : <Reads request={request} pick={pick} />;
  return (
    <View testID="key-card" style={styles.card}>
      <KeyHead
        headRef={head}
        above={
          <ByLine line={{ before: `${agentOf(request)} on `, computer, after: ` ${asksText(request)}` }} onComputer={props.onComputer} />
        }
        name={title.text}
        before={title.before}
        odd={oddOf(title)}
        below={[title.local && words.local(computer), request.submit && words.submits].filter(Boolean).join(" ") || undefined}
      />
      {/* The command stands right under the name then: the rest of its card is longer than the screen. */}
      {large && !fill ? scope : null}
      <AgentSays why={request.why} />
      {tight ? null : reads}
      {large && !fill ? null : scope}
      {/* Above the fields: with the keyboard open, what stands under them is behind it. */}
      {view.note ? <Message>{words.notes[view.note]}</Message> : null}
      {(open || sending) && !passkey ? (
        <>
          {fill ? <SearchLine host={siteHost(request.site)} code={isCode(request)} /> : null}
          <KeyFields
            fields={fieldsOf(request, view, card)}
            disabled={sending}
            onType={(i, text) => card?.type(i, text)}
            onLast={() => moveReader(() => give.current)}
          />
        </>
      ) : null}
      {tight ? reads : null}
      {late ? <Message>{words.late}</Message> : null}
      {step === "unsure" ? <Message>{words.unsure}</Message> : null}
      {view.error ? <Message kind="error">{errorText(view.error)}</Message> : null}
      <View style={styles.buttons}>
        {step === "unsure" ? null : <Button title={words.refuse} grow onPress={() => void card?.refuse()} disabled={sending || busy} />}
        {step === "locked" ? <Button title={words.unlock} kind="primary" grow onPress={() => void card?.unlock()} /> : null}
        {open || sending ? (
          <Button
            ref={give}
            title={giveText(request, pick, passkey, end)}
            wrap={!!pick}
            kind="primary"
            grow
            onPress={() => void card?.send()}
            disabled={open && (!view.ready || busy)}
            busy={sending}
            testID="give"
          />
        ) : null}
      </View>
    </View>
  );
}

/** How the values get there, and where a program gets them, what could still become of them. */
function Reads({ request, pick }: { request: SignedRequest; pick: Duration }) {
  const how = howText(request, pick);
  return (
    <>
      <IconLine icon="key">
        {how.text}
        {how.code}
        {how.end}
      </IconLine>
      {request.method === "fill" ? null : <IconLine icon="eye">{couldText(request)}</IconLine>}
      {staysTexts(request).map((text) => (
        <IconLine key={text} icon="computer">
          {text}
        </IconLine>
      ))}
    </>
  );
}

function PasskeyLine({ computer }: { computer: string }) {
  return (
    <IconLine icon="key">
      <Text style={styles.strong}>{words.passkey.what}</Text> {words.passkey.how(computer)}
    </IconLine>
  );
}

function fieldsOf(request: SignedRequest, view: CardView, card?: RequestCard): CardField[] {
  const one = isOneKey(request);
  return request.fields.map((field, i) => {
    const note = view.notes[i];
    return {
      label: one ? words.key : labelOf(field),
      called: calledOf(field),
      kind: field.kind,
      hint: isCode(request) ? words.before(timeText(request.deadline, view.now)) : undefined,
      into: request.method === "env" && !one ? field.name : undefined,
      typed: card?.text(i) ?? "",
      error: note && words.fields[note === "lines" && !one ? "linesOther" : note],
    };
  });
}

/** What the values may be used for: this command, or with a time also those that follow. */
function Scope(props: { end: string; request: SignedRequest; view: CardView; disabled: boolean; onPick: (duration: Duration) => void }) {
  const { request, view } = props;
  const { pick } = view;

  const fill = request.method === "fill";
  const choices = choicesFor(request);
  if (fill && !choices.length) return null;
  return (
    <KeyBox
      kind={pick ? "time" : "once"}
      label={fill ? undefined : !choices.length ? words.once : pick ? words.planned : words.thisCommand}
      testID="key-scope"
    >
      {fill ? null : <KeyCommand request={request} />}
      {choices.length ? (
        <TimeChoice
          label={words.howLong}
          options={choices.map((value) => ({ value, label: words.times[value] }))}
          value={pick}
          asked={request.duration}
          askedLabel={words.asked}
          disabled={props.disabled}
          onPick={props.onPick}
        />
      ) : null}
      {pick ? <KeyClock big={fill ? words.pageAgain : words.andAny} small={words.until(props.end)} note={words.important} /> : null}
    </KeyBox>
  );
}

/** The width of a letter, at most, as a part of its size. */
const LETTER = 0.61;

/**
 * No password manager offers the entry of another site by itself, so the person searches for it. The host stands in the
 * sentence if it fits on one line. It is whole at the top of the card, and Copy takes all of it.
 */
function SearchLine({ host, code }: { host: string; code: boolean }) {
  const { colors } = useTheme();
  const scale = useTextScale();
  const large = useLargeText();
  const [width, setWidth] = useState(0);
  const [copied, setCopied] = useState(false);
  const fits = !width || (host.length + 1) * LETTER * FIND_SIZE * scale <= width;
  const label = copied ? words.copied : words.copy;
  const copy = () =>
    void Clipboard.setStringAsync(host).then(
      () => {
        setCopied(true);
        AccessibilityInfo.announceForAccessibilityWithOptions(words.copied, { queue: true });
      },
      () => undefined,
    );
  return (
    <View testID="key-find" style={styles.find}>
      <Text style={[styles.findText, { color: colors.text2 }]} onLayout={(e) => setWidth(e.nativeEvent.layout.width)}>
        {`${words.search(code)}${fits ? host : words.thisAddress}.`}
        {/* A word at the end of the sentence, where a button would push the field down. */}
        {large ? (
          <>
            {" "}
            <Text
              accessibilityRole="button"
              accessibilityLabel={copied ? undefined : words.copySite}
              onPress={copy}
              style={[styles.copyWord, { color: colors.accentInk }]}
            >
              {label}
            </Text>
          </>
        ) : null}
      </Text>
      {large ? null : <Button size="small" title={label} accessibilityLabel={copied ? undefined : words.copySite} onPress={copy} />}
    </View>
  );
}

const FIND_SIZE = 14;
const styles = StyleSheet.create({
  card: { gap: 16 },
  buttons: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  strong: { fontFamily: MONO, fontWeight: "700" },
  find: { flexDirection: "row", alignItems: "center", gap: 12 },
  findText: { fontFamily: MONO, fontSize: FIND_SIZE, lineHeight: 21, flex: 1 },
  copyWord: { fontWeight: "600", textDecorationLine: "underline" },
});
