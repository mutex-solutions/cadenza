// What opens from the Notifications page: the times of quiet hours, Preview, and Recent.
import { useState } from "react";
import { Platform, Pressable, StyleSheet, View } from "react-native";
import { quietTimeError, showsChoices, showsNow, showsWaits, timeAgo, withShows, type Shows } from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { carriers, stepped, typedTime } from "../../../lib/oneForAll";
import type { RecentLine } from "../../../lib/recentNotifications";
import { MONO, useTheme } from "../../../theme";
import { CellGroup } from "../../../ui/CellGroup";
import { Icon } from "../../../ui/Icon";
import { KeepRoom } from "../../../ui/KeepRoom";
import { Note } from "../../../ui/Note";
import { RadioGroup, SettingRadio } from "../../../ui/SettingChoice";
import { SettingSheet } from "../../../ui/SettingSheet";
import { Text, TextInput } from "../../../ui/Text";
import { useLargeText } from "../../../ui/useLargeText";

const words = S.notifications;
const STEP = 30;
const isTime = (t: string) => !quietTimeError(t, t === "00:00" ? "00:01" : "00:00");

type Quiet = NotificationSettings["quiet"];

/** From and Until. What is typed is kept when the sheet closes, unless it can't be. */
export function QuietSheet(props: { quiet: Quiet; onClose: () => void; onSave: (times: { start: string; end: string }) => void }) {
  const [start, setStart] = useState(props.quiet.start);
  const [end, setEnd] = useState(props.quiet.end);
  const times = { start: typedTime(start), end: typedTime(end) };
  const problem = quietTimeError(times.start, times.end);
  const close = () => {
    if (!problem && (times.start !== props.quiet.start || times.end !== props.quiet.end)) props.onSave(times);
    props.onClose();
  };
  return (
    <SettingSheet visible title={words.quiet} held={!!problem} onClose={close} testID="quiet-sheet">
      <View>
        <CellGroup>
          <TimeRow title={words.from} value={start} onChange={setStart} />
          <TimeRow title={words.until} value={end} onChange={setEnd} />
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
        <Text style={[styles.title, styles.strong, { color: colors.text }]}>{title}</Text>
        <Text style={[styles.small, { color: colors.text2 }]}>{body}</Text>
      </View>
    </View>
  );
}

/** What a notification shows, with an example, and who carries the names on their way. */
export function PreviewSheet(props: {
  settings: NotificationSettings;
  pushes: readonly (PushConfig | null | undefined)[];
  busy: boolean;
  onClose: () => void;
  onChange: (change: (now: NotificationSettings) => NotificationSettings) => void;
}) {
  const now = showsNow(props.settings);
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
      <View>
        <RadioGroup name={words.preview}>
          {choices.map((c) => (
            <SettingRadio
              key={c.value}
              title={c.label}
              label={way(c.value) ? `${c.label}. ${way(c.value)}` : c.label}
              checked={now === c.value}
              // Nobody shows more before the page can say who carries it.
              disabled={props.busy || props.pushes.some((p) => showsWaits(c.value, p))}
              onPick={() => props.onChange((s) => withShows(s, c.value))}
            />
          ))}
        </RadioGroup>
        <KeepRoom ghosts={choices.flatMap((c) => (way(c.value) ? [<Note key={c.value}>{way(c.value)}</Note>] : []))}>
          {way(now) ? <Note>{way(now)}</Note> : null}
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
              <Text style={[styles.title, { color: colors.text }]}>{titleOf(l)}</Text>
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
