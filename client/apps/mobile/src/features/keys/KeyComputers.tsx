import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { keyCalls } from "@cadenza/app-state/keys/calls";
import { buttonWord, callsOf, computerButtons, Computers, pairingWords, type Computer } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText, useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { PairHelper } from "./PairHelper";
import type { ComputerSlot } from "./slots";

/** The computers with a helper, and the only buttons that allow, block or remove one. */
export function KeyComputers({ machine, crypto, pins, store }: ComputerSlot) {
  const { client } = useApp();
  const list = useMemo(
    () =>
      new Computers(
        { crypto, pins, store },
        callsOf(async () => (await client.call("me")).owner_id, keyCalls(client)),
      ),
    [client, crypto, pins, store],
  );
  const { computers, open, comparing, busy, error } = useSyncExternalStore(list.subscribe, list.getState);
  useEffect(() => list.start(machine), [list, machine]);
  const [removing, setRemoving] = useState<Computer | null>(null);
  const opened = computers?.find((c) => c.row.machine === open);
  return (
    <View style={styles.list}>
      {error && !comparing ? <Note tone="error">{errorText(error)}</Note> : null}
      {error && !computers ? <LinkButton label={pairingWords.again} onPress={() => void list.load()} /> : null}
      {computers?.length === 0 ? <Note>{pairingWords.none}</Note> : null}
      {computers?.length ? (
        <CellGroup testID="key-computers">
          {computers.map((c) => (
            <Cell
              key={c.row.machine}
              title={c.name}
              sub={lines(c)}
              checked={c === opened}
              chevron
              onPress={() => void list.toggle(c.row.machine)}
              testID={`computer-${c.row.machine}`}
            />
          ))}
        </CellGroup>
      ) : null}
      {opened ? (
        <View style={styles.buttons}>
          <ComputerNotes computer={opened} />
          {computerButtons(opened).map((button) => (
            <Button
              key={button}
              size="small"
              title={buttonWord(agentKeys, button, opened.name)}
              kind={button === "remove" ? "danger" : "secondary"}
              disabled={busy}
              onPress={() => (button === "remove" ? setRemoving(opened) : void list.press(button, opened))}
            />
          ))}
        </View>
      ) : null}
      {comparing ? (
        <PairHelper
          key={comparing.computer.row.statement}
          {...comparing}
          busy={busy}
          error={error ? errorText(error) : ""}
          onSame={(name, oneLogin) => void list.same(name, oneLogin)}
          onClose={list.stopComparing}
        />
      ) : null}
      <ConfirmSheet
        visible={removing !== null}
        title={agentKeys.remove(removing?.name ?? "")}
        message={pairingWords.removing}
        confirmLabel={agentKeys.remove(removing?.name ?? "")}
        cancelLabel={pairingWords.cancel}
        danger
        onConfirm={() => {
          if (removing) void list.press("remove", removing);
          setRemoving(null);
        }}
        onCancel={() => setRemoving(null)}
      />
    </View>
  );
}

const warning = (c: Computer) => (c.warn === "yes" ? agentKeys.admin : agentKeys.unknown);

const lines = (c: Computer) =>
  [agentKeys.states[c.row.state as keyof typeof agentKeys.states], c.warn !== "no" && warning(c).title(c.name)].filter(Boolean).join("\n");

/** What the person should know before pressing a button of it. */
function ComputerNotes({ computer: c }: { computer: Computer }) {
  return (
    <>
      {c.warn !== "no" ? <Note tone="strong">{warning(c).text}</Note> : null}
      {c.why ? <Note>{c.why === "update" ? pairingWords.update : pairingWords.unchecked}</Note> : null}
      {c.pair && c.pin && !c.fits ? <Note tone="strong">{pairingWords.newHelper(c.name)}</Note> : null}
    </>
  );
}

const styles = StyleSheet.create({
  list: { gap: 12, paddingTop: 12 },
  buttons: { gap: 8 },
});
