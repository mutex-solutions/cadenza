/** What became of a request: in use with Stop, or how it ended. What it says is decided in @cadenza/app-state/keys/receipt. */
import { StyleSheet, View } from "react-native";
import type { KnownRow } from "@cadenza/app-state/keys/known";
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { faceOf, type KeyLog } from "@cadenza/app-state/keys/receipt";
import { agentKeys, keptText } from "@cadenza/strings/agentKeys";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { Text } from "../../ui/Text";
import { KeyBox } from "./KeyBox";
import { KeyClock } from "./KeyClock";
import { KeyCommand } from "./KeyCommand";
import { KeyHead } from "./KeyHead";
import { AgentSays, ByLine, oddOf, Plain } from "./KeyLines";
import { useNow } from "./useNow";

const words = agentKeys.receipt;

export function KeyReceipt(props: {
  known: KnownRow;
  request: SignedRequest;
  busy: boolean;
  error?: unknown;
  onStop: () => void;
  onComputer: () => void;
}) {
  const { known, request } = props;
  const face = faceOf(known, request, useNow());
  const { title, clock, command } = face;
  const stop = face.stop ? <Button title={words.stop} onPress={props.onStop} busy={props.busy} /> : null;
  return (
    <View testID="key-receipt" style={styles.receipt}>
      <KeyHead
        above={<ByLine line={face.above} onComputer={props.onComputer} />}
        name={title.text}
        before={title.before}
        odd={oddOf(title)}
        below={face.below}
        by={face.by ? <ByLine line={face.by} onComputer={props.onComputer} /> : undefined}
      />
      {props.error ? <Message kind="error">{errorText(props.error)}</Message> : null}
      {clock ? (
        <KeyBox kind="time" testID="key-in-use">
          <KeyClock {...clock} />
          {stop}
          <Plain>{words.running}</Plain>
        </KeyBox>
      ) : (
        stop
      )}
      {face.reason ? <Plain strong>{face.reason}</Plain> : null}
      {command ? (
        <KeyBox kind="once" label={command}>
          <KeyCommand request={request} />
        </KeyBox>
      ) : null}
      {face.log ? <Log log={face.log} /> : null}
      {face.why ? <AgentSays why={face.why} /> : null}
      {face.kept ? <Plain>{keptText(face.kept, known.computer)}</Plain> : null}
    </View>
  );
}

/** Each use with its time and result, never what a program printed. */
function Log({ log }: { log: KeyLog }) {
  const { colors } = useTheme();
  const line = { borderColor: colors.line };
  return (
    <View testID="key-log" style={styles.log}>
      <Text accessibilityRole="header" style={[styles.usage, { color: colors.text }]}>
        {log.usage}
      </Text>
      {log.items.length ? (
        <View style={[styles.uses, line]}>
          {log.items.map((item, i) => (
            <View key={i} accessible style={[styles.use, line, i === 0 && styles.first]}>
              <Text style={[styles.what, item.what === undefined && styles.quiet, { color: item.what ? colors.text : colors.text2 }]}>
                {item.what ?? words.omitted}
              </Text>
              <Text style={[styles.about, { color: item.bad ? colors.danger : colors.muted }]}>{item.about}</Text>
            </View>
          ))}
          {log.hidden ? (
            <View style={[styles.use, line]}>
              <Text style={[styles.what, styles.quiet, { color: colors.text2 }]}>{words.more(log.hidden)}</Text>
            </View>
          ) : null}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  receipt: { gap: 16 },
  log: { gap: 8 },
  usage: { fontFamily: MONO, fontSize: 15, lineHeight: 22, fontWeight: "600" },
  uses: { borderWidth: 1, borderRadius: 10, overflow: "hidden" },
  use: { borderTopWidth: 1, paddingVertical: 9, paddingHorizontal: 14 },
  first: { borderTopWidth: 0 },
  what: { fontFamily: MONO, fontSize: 14, lineHeight: 21, fontWeight: "500" },
  quiet: { fontWeight: "400" },
  about: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
