import { useCallback, useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { copyWhere, personLabel } from "@cadenza/app-state";
import type { Person, PersonPage } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SettingSwitch } from "../../ui/SettingChoice";
import { SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { aboutPerson } from "./aboutPerson";

/** One person: what you sent each other, Always accept and Block. */
export function PersonSheet(props: { person: Person | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [page, setPage] = useState<PersonPage | null>(null);
  const [error, setError] = useState("");
  const p = props.person;

  const load = useCallback(() => {
    if (!p) return;
    client.call("person", { params: { id: p.id } }).then(setPage, (e: unknown) => setError(errorText(e)));
  }, [client, p]);
  useEffect(() => {
    setPage(null);
    setError("");
    load();
  }, [load]);

  async function act(f: () => Promise<unknown>, done: string, close = false) {
    setError("");
    try {
      await f();
      toast(done);
      if (close) props.onClose();
      else load();
    } catch (e) {
      setError(errorText(e));
    }
  }

  if (!p) return null;
  const first = p.name.split(" ")[0] || (p.handle ? `@${p.handle}` : "them");
  const sent = (page?.sent ?? []).filter((c) => c.state !== "removed");
  return (
    <SettingSheet visible title={personLabel(p)} onClose={props.onClose} testID="person-sheet">
      <Text style={[styles.hint, { color: colors.muted }]}>{[aboutPerson(p), p.server].filter(Boolean).join(" · ")}</Text>
      <SettingLabel>{`You sent ${first}`}</SettingLabel>
      <CellGroup>
        {sent.map((c) => (
          <Cell
            key={c.id}
            title={c.title}
            sub={copyWhere(c)}
            right={
              <LinkButton
                label="Take back"
                danger
                accessibilityLabel={`Take back ${c.title}`}
                onPress={() => void act(() => client.call("copy-remove", { params: { id: c.id } }), S.people.copyTakenBack)}
              />
            }
          />
        ))}
        {sent.length > 1 ? (
          <SettingRow
            tone="danger"
            title={`Take back all ${sent.length}`}
            onPress={() =>
              void act(() => client.call("person-take-back", { params: { id: p.id } }), `Took back ${sent.length} from ${first}`)
            }
          />
        ) : null}
        {page && !sent.length ? <SettingRow title={S.phoneSettings.none} /> : null}
      </CellGroup>
      {sent.length ? <Note>They may already have seen it.</Note> : null}
      <SettingLabel>{`${first} sent you`}</SettingLabel>
      <CellGroup>
        {(page?.received ?? []).map((x) => (
          <Cell
            key={x.id}
            title={x.title || "A shared artifact"}
            sub={x.state === "pending" ? "Waiting for your OK" : x.state.charAt(0).toUpperCase() + x.state.slice(1)}
          />
        ))}
        {page && !page.received.length ? <SettingRow title={S.phoneSettings.none} /> : null}
      </CellGroup>
      <CellGroup>
        <SettingSwitch
          title={S.sharing.acceptAlways}
          value={!!page?.always}
          onChange={() =>
            void act(
              () => client.call(page?.always ? "person-always-remove" : "person-always", { params: { id: p.id } }),
              page?.always ? `${first}'s next share will ask first` : `${first} can share with you directly`,
            )
          }
        />
        <SettingRow
          tone="danger"
          title={`Block ${first}`}
          onPress={() =>
            void act(() => client.call("person-block", { params: { id: p.id } }), `Blocked ${first}. What they sent you is removed`, true)
          }
        />
      </CellGroup>
      {error ? <Note tone="error">{error}</Note> : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
