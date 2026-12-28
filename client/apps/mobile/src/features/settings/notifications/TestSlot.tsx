import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../../theme";
import { CellGroup } from "../../../ui/CellGroup";
import { FaultRow } from "../../../ui/FaultRow";
import { Icon } from "../../../ui/Icon";
import { KeepRoom } from "../../../ui/KeepRoom";
import { QuietButton } from "../../../ui/QuietButton";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";
import { useTextScale } from "../../../ui/useLargeText";
import type { Notifications } from "./useNotifications";
import type { useTest } from "./useTest";

const words = S.notifications;

/** Test all devices. What became of the test stands in the button; a failure takes its place, as tall as the button. */
export function TestSlot({ n, test, limit }: { n: Notifications; test: ReturnType<typeof useTest>; limit: number }) {
  const { colors } = useTheme();
  const scale = useTextScale();
  const sources = n.sources ?? [];
  const many = sources.length > 1;
  // Where something is known to be wrong, that is mended first.
  const ready = n.allowed && !n.limit?.blocked && !n.unavailable ? sources.filter((s) => s.on && !s.trouble) : [];
  const { state } = test;
  // Another set of sources than the test went to: the button says its name again, and the result stays in Recent.
  const results = state.is === "done" ? state.results.filter((r) => ready.some((s) => s.id === r.id)) : [];
  const told = state.is === "done" && results.length === state.results.length && results.length === ready.length;
  const bad = told ? results.find((r) => r.result.is !== "arrived") : undefined;
  const running = state.is === "sending" || state.is === "waiting";
  const run = () => void test.run(ready.map((s) => s.id));
  const line = (name: string, seconds: number) => (many ? `${name} · ${words.arrived(seconds)}` : words.arrived(seconds));

  const fault = (name: string, late: boolean, onFix?: () => void) => (
    <CellGroup>
      <FaultRow
        testID={onFix && "test-fault"}
        head={many ? name : undefined}
        words={late ? words.noReply(limit) : words.sendFailed}
        fix={{ label: late ? words.reconnect : words.retry, disabled: n.busy, onPress: onFix ?? (() => undefined) }}
      />
    </CellGroup>
  );
  const longest = sources.reduce((a, s) => (s.name.length > a.length ? s.name : a), "");
  const button = (inner: ReactNode, label: string) => (
    <QuietButton grow testID="notify-test" title={label} disabled={running || n.busy || !ready.length} onPress={run}>
      {inner}
    </QuietButton>
  );
  const text = (t: string, color: string) => <Text style={[styles.text, styles.middle, { color }]}>{t}</Text>;
  const live = () => {
    if (bad) {
      const late = bad.result.is === "late";
      return fault(bad.name, late, () => {
        // Registered anew, the test tells whether that helped.
        if (late) void n.mend(bad.id).then(run);
        else run();
      });
    }
    if (running) {
      const said = state.is === "waiting" ? words.waiting(state.seconds) : words.sending;
      return button(text(said, colors.muted), said);
    }
    if (told && results.length) {
      const said = results.map((r) => line(r.name, r.result.is === "arrived" ? r.result.seconds : 0));
      return button(
        <>
          <Icon name="check" size={20 * scale} color={colors.good} />
          <View style={styles.lines}>
            {said.map((t) => (
              <LiveText key={t} style={[styles.text, { color: colors.good }]}>
                {t}
              </LiveText>
            ))}
          </View>
        </>,
        said.join(", "),
      );
    }
    return button(
      <>
        <Icon name="send" size={20 * scale} color={ready.length ? colors.text : colors.muted} />
        {text(words.test, ready.length ? colors.text : colors.muted)}
      </>,
      words.test,
    );
  };
  return (
    <KeepRoom
      ghosts={[
        fault(longest, true),
        <View key="lines" style={styles.room}>
          {sources.map((s) => (
            <Text key={s.id} style={styles.text}>
              {line(s.name, limit)}
            </Text>
          ))}
        </View>,
      ]}
    >
      {live()}
    </KeepRoom>
  );
}

const styles = StyleSheet.create({
  /** The button's own edge, sides and sign, around every result it may have to show. */
  room: { minHeight: 52, paddingVertical: 9, paddingLeft: 47, paddingRight: 19 },
  middle: { textAlign: "center" },
  lines: { flexShrink: 1 },
  text: { fontFamily: MONO, fontSize: 16, lineHeight: 22, flexShrink: 1 },
});
