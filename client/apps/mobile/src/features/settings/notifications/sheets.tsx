// What opens from the Notifications page: the times of quiet hours, Preview, and Recent.
import { useState } from "react";
import { Platform, Pressable, StyleSheet, View } from "react-native";
import { KIND_SWITCHES, quietTimeError, showsChoices, showsNow, showsWaits, timeAgo, type Shows } from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import type { NotifyChange } from "../../../lib/keptNotify";
import { carriers, stepped, typedTime } from "../../../lib/oneForAll";
import type { RecentLine } from "../../../lib/recentNotifications";
import { MONO, useTheme } from "../../../theme";
import { CellGroup } from "../../../ui/CellGroup";
import { Icon } from "../../../ui/Icon";
import { KeepRoom } from "../../../ui/KeepRoom";
import { Note } from "../../../ui/Note";
import { RadioGroup, SettingRadio } from "../../../ui/SettingChoice";
import { SettingRow } from "../../../ui/SettingRow";
import { SettingSheet } from "../../../ui/SettingSheet";
import { Text, TextInput } from "../../../ui/Text";
import { Title } from "../../../ui/Title";
import { useLargeText } from "../../../ui/useLargeText";

const words = S.notifications;
const STEP = 30;
const isTime = (t: string) => !quietTimeError(t, t === "00:00" ? "00:01" : "00:00");

type Quiet = NotificationSettings["quiet"];

/** A source with its own settings; a sheet names each of them while they differ. */
interface One {
  id: string;
  name: string;
  settings: NotificationSettings;
}
type Kind = (typeof KIND_SWITCHES)[number]["key"];

const onOff = (on: boolean) => (on ? S.phoneSettings.on : S.phoneSettings.off);

/** What each source has, a row each. */
function EachSays({ each, say }: { each: readonly One[]; say: (s: NotificationSettings) => string }) {
  return (
    <CellGroup>
      {each.map((s) => (
        <SettingRow key={s.id} testID={`each-${s.id}`} title={s.name} value={say(s.settings)} />
      ))}
    </CellGroup>
  );
}

/** Which sources send a kind, while not all do. */
export function KindSheet(props: { kind: Kind; each: readonly One[]; onClose: () => void }) {
  const title = KIND_SWITCHES.find((k) => k.key === props.kind)?.what ?? "";
  return (
    <SettingSheet visible title={title} onClose={props.onClose} testID="kind-sheet">
      <EachSays each={props.each} say={(s) => onOff(s[props.kind])} />
    </SettingSheet>
  );
}

/**
 * From and Until. What is typed is kept when the sheet closes, unless it can't be. each: the sources, while theirs
 * differ. Then their times stand above, and one that is pressed becomes the time for all; closing alone saves nothing.
 */
export function QuietSheet(props: {
  quiet: Quiet;
  readOnly: boolean;
  each?: readonly One[];
  onClose: () => void;
  onSave: (times: { start: string; end: string }) => void;
}) {
  // As they were when it opened: a source that answers meanwhile must not change what is being chosen.
  const [each] = useState(props.each);
  const [picked, setPicked] = useState<string>();
  const [start, setStart] = useState(props.quiet.start);
  const [end, setEnd] = useState(props.quiet.end);
  if (props.readOnly) {
    return (
      <SettingSheet visible title={words.quiet} onClose={props.onClose} testID="quiet-sheet">
        <EachSays each={each ?? []} say={({ quiet }) => (quiet.on ? `${quiet.start}–${quiet.end}` : onOff(false))} />
      </SettingSheet>
    );
  }
  const times = { start: typedTime(start), end: typedTime(end) };
  const problem = quietTimeError(times.start, times.end);
  const typed = (was: string, set: (time: string) => void) => (time: string) => {
    set(time);
    // Leaving a field without a change is no typing.
    if (time !== was) setPicked(undefined);
  };
  const close = () => {
    if (!problem && (picked || times.start !== props.quiet.start || times.end !== props.quiet.end)) props.onSave(times);
    props.onClose();
  };
  return (
    <SettingSheet visible title={words.quiet} held={!!problem} onClose={close} testID="quiet-sheet">
      {each ? (
        <RadioGroup name={words.quiet}>
          {each.map(({ id, name, settings: { quiet } }) =>
            quiet.on ? (
              <SettingRadio
                key={id}
                testID={`each-${id}`}
                title={name}
                says={`${quiet.start}–${quiet.end}`}
                checked={picked === id}
                onPick={() => {
                  setPicked(id);
                  setStart(quiet.start);
                  setEnd(quiet.end);
                }}
              />
            ) : (
              <SettingRow key={id} testID={`each-${id}`} title={name} value={onOff(false)} />
            ),
          )}
        </RadioGroup>
      ) : null}
      <View>
        <CellGroup>
          <TimeRow title={words.from} value={start} onChange={typed(start, setStart)} />
          <TimeRow title={words.until} value={end} onChange={typed(end, setEnd)} />
        </CellGroup>
        <KeepRoom ghosts={[<Note key="room">{quietTimeError("", "")}</Note>]}>
          {problem ? <Note tone="error">{problem}</Note> : null}
        </KeepRoom>
      </View>
    </SettingSheet>
  );
}

function TimeRow(props: { title: string; value: string; onChange: (time: string) => void }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const time = typedTime(props.value);
  const step = (by: number, name: string, sign: string) => (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${props.title}, ${name}`}
      accessibilityState={{ disabled: !isTime(time) }}
      disabled={!isTime(time)}
      onPress={() => props.onChange(stepped(time, by))}
      style={({ pressed }) => [styles.step, { backgroundColor: pressed ? colors.line : colors.surface }]}
    >
      <Text style={[styles.sign, { color: colors.text }]}>{sign}</Text>
    </Pressable>
  );
  return (
    <View style={[styles.time, large && styles.timeLarge]}>
      <Text style={[styles.title, styles.grow, { color: colors.text }]}>{props.title}</Text>
      <View style={styles.stepper}>
        {step(-STEP, words.earlier, "−")}
        <TextInput
          accessibilityLabel={props.title}
          value={props.value}
          onChangeText={props.onChange}
          onBlur={() => props.onChange(time)}
          maxLength={5}
          selectTextOnFocus
          keyboardType={Platform.OS === "ios" ? "numbers-and-punctuation" : "numeric"}
          style={[styles.input, { color: colors.text, borderColor: colors.edge, backgroundColor: colors.sheet }]}
        />
        {step(STEP, words.later, "+")}
      </View>
    </View>
  );
}

const EXAMPLES: Record<Shows, { title: string; body: string }> = {
  nothing: { title: words.exampleApp, body: words.exampleNobody },
  who: { title: words.exampleWho, body: words.exampleWhere },
  everything: { title: words.exampleWho, body: words.exampleQuestion },
};

function Example({ shows }: { shows: Shows }) {
  const { colors } = useTheme();
  const { title, body } = EXAMPLES[shows];
  return (
    <View style={[styles.example, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
      <Icon name="bell" size={20} color={colors.text2} />
      <View style={styles.grow}>
        <Title style={[styles.title, styles.strong, { color: colors.text }]}>{title}</Title>
        <Text style={[styles.small, { color: colors.text2 }]}>{body}</Text>
      </View>
    </View>
  );
}

/** The words of what a source's notifications show. */
export const showsWord = (s: NotificationSettings): string => {
  const now = showsNow(s);
  return showsChoices(s).find((c) => c.value === now)?.label ?? "";
};

/** What a notification shows, with an example, and who carries the names on their way. */
export function PreviewSheet(props: {
  settings: NotificationSettings;
  each: readonly One[];
  /** The sources don't show the same: then no choice is the chosen one. */
  varies: boolean;
  pushes: readonly (PushConfig | null | undefined)[];
  busy: boolean;
  onClose: () => void;
  onChange: (change: NotifyChange, onLate: () => void) => void;
}) {
  const now = showsNow(props.settings);
  /** The last choice came after a newer one, which shows now. */
  const [late, setLate] = useState(false);
  const pick = (shows: Shows) => {
    setLate(false);
    props.onChange({ shows }, () => setLate(true));
  };
  // They stay until the sheet closes, so nothing moves under the finger that chose for all.
  const [named] = useState(props.varies);
  const choices = showsChoices(props.settings);
  const through = carriers(props.pushes, Platform.OS === "ios" ? "ios" : "android");
  const way = (shows: Shows) =>
    !through || shows === "nothing" ? "" : shows === "who" ? words.namesGo(through) : words.questionsGo(through);
  return (
    <SettingSheet visible title={words.preview} onClose={props.onClose} testID="preview-sheet">
      <View accessibilityElementsHidden importantForAccessibility="no-hide-descendants" testID="preview-example">
        <KeepRoom
          ghosts={choices.map((c) => (
            <Example key={c.value} shows={c.value} />
          ))}
        >
          <Example shows={now} />
        </KeepRoom>
      </View>
      {named ? <EachSays each={props.each} say={showsWord} /> : null}
      <View>
        <RadioGroup name={words.preview}>
          {choices.map((c) => (
            <SettingRadio
              key={c.value}
              title={c.label}
              label={way(c.value) ? `${c.label}. ${way(c.value)}` : c.label}
              checked={!props.varies && now === c.value}
              // Nobody shows more before the page can say who carries it.
              disabled={props.busy || props.pushes.some((p) => showsWaits(c.value, p))}
              onPick={() => pick(c.value)}
            />
          ))}
        </RadioGroup>
        <KeepRoom ghosts={choices.flatMap((c) => (way(c.value) ? [<Note key={c.value}>{way(c.value)}</Note>] : []))}>
          {late ? <Note tone="error">{words.choseSince}</Note> : way(now) ? <Note>{way(now)}</Note> : null}
        </KeepRoom>
      </View>
    </SettingSheet>
  );
}

const FAILED = { disconnected: words.disconnected, late: words.noReply(10), cant: words.sendFailed };

function titleOf({ what }: RecentLine): string {
  if (what.is === "test") return words.recentTest;
  return what.is === "quiet" ? words.duringQuiet(what.count) : what.title;
}

const age = (at: number) => {
  const ago = timeAgo(at);
  return ago === "now" ? words.justNow : ago.replace(" ", "\u00a0");
};

/** What came last, from every source. many: each line says its source. */
export function RecentSheet(props: { lines: readonly RecentLine[]; many: boolean; onClose: () => void }) {
  const { colors } = useTheme();
  // Not by who is signed in now: a line never loses its source.
  const named = props.many || new Set(props.lines.map((l) => l.source)).size > 1;
  return (
    <SettingSheet visible title={words.recent} onClose={props.onClose} testID="recent-sheet">
      <CellGroup>
        {props.lines.map((l) => {
          const said = [named ? l.name : "", age(l.at), l.failed ? FAILED[l.failed] : ""].filter(Boolean).join(" · ");
          return (
            <View key={l.key} accessible accessibilityLabel={`${titleOf(l)}, ${said}`} style={styles.line}>
              <Title style={[styles.title, { color: colors.text }]}>{titleOf(l)}</Title>
              <Text style={[styles.small, { color: l.failed ? colors.danger : colors.muted }]}>{said}</Text>
            </View>
          );
        })}
      </CellGroup>
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  time: { flexDirection: "row", alignItems: "center", gap: 8, minHeight: 50, paddingVertical: 3, paddingHorizontal: 16 },
  timeLarge: { flexWrap: "wrap" },
  grow: { flex: 1, flexBasis: "auto" },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 22 },
  strong: { fontWeight: "600" },
  line: { minHeight: 50, paddingVertical: 8, paddingHorizontal: 16 },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  stepper: { flexDirection: "row", alignItems: "center", gap: 6, marginLeft: "auto" },
  step: { minWidth: 44, minHeight: 44, borderRadius: 10, alignItems: "center", justifyContent: "center" },
  sign: { fontFamily: MONO, fontSize: 20, fontWeight: "700" },
  input: {
    fontFamily: MONO,
    fontSize: 16,
    fontWeight: "600",
    textAlign: "center",
    minHeight: 44,
    minWidth: 74,
    paddingHorizontal: 4,
    borderWidth: 1,
    borderRadius: 10,
  },
  example: { flexDirection: "row", gap: 10, borderWidth: 1, borderRadius: 16, paddingVertical: 12, paddingHorizontal: 14 },
});
