/** Every request, those that wait first. The rules are in @cadenza/app-state/keys/receipt. */
import { useEffect, useMemo, useSyncExternalStore } from "react";
import { AppState, StyleSheet, View } from "react-native";
import { historyFace, receiptWords, RequestHistory } from "@cadenza/app-state/keys/receipt";
import { strongest } from "@cadenza/key-card";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { IconButton } from "../../ui/IconButton";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import type { HistorySlot } from "./slots";

export function KeyHistory({ onOpenRequest, onOpenComputer, crypto, pins, store }: HistorySlot) {
  const { client } = useApp();
  const history = useMemo(() => new RequestHistory({ client, tools: { crypto, pins, store }, strongest }), [client, crypto, pins, store]);
  const { rows, shown, known, error } = useSyncExternalStore(history.subscribe, history.getState);
  // A request may have come, or run out, while the app was away.
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => (state === "active" ? history.back() : history.leave()));
    const stop = history.start();
    return () => {
      sub.remove();
      stop();
    };
  }, [history]);
  return (
    <View style={styles.list}>
      {error ? <Note tone="error">{errorText(error)}</Note> : null}
      {error ? <LinkButton label={S.names.again} onPress={() => void history.load()} /> : null}
      {rows?.length === 0 ? <Note>{receiptWords.none}</Note> : null}
      {rows?.length ? (
        <CellGroup testID="key-history">
          {rows.slice(0, shown).map((row) => {
            const { title, about, outcome, toComputer } = historyFace(row, known.get(row.id));
            const open = () => onOpenComputer(row.machine);
            return (
              <Cell
                key={row.id}
                title={title}
                sub={[about, outcome].filter(Boolean).join("\n")}
                right={<IconButton icon="server" label={toComputer} onPress={open} />}
                actions={[{ label: toComputer, onPress: open }]}
                onPress={() => onOpenRequest(row.id)}
                testID={`request-${row.id}`}
              />
            );
          })}
        </CellGroup>
      ) : null}
      {rows && rows.length > shown ? <LinkButton label={receiptWords.more} onPress={history.more} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({ list: { gap: 12, paddingTop: 12 } });
