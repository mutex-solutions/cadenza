import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { copyWhere, knowsNames, personLabel, wasLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PeopleSettings, Person, PersonPage } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { YourName } from "../names/YourName";
import { MentionSettings } from "./MentionSettings";
import { useLoadError } from "./settingsErrors";

const WHO = [
  { value: "approve", title: "Anyone, after you accept", help: "First shares from someone new wait for your OK." },
  { value: "contacts", title: "Only people you always accept", help: "Everyone else is turned away." },
  { value: "nobody", title: "Nobody", help: "No one can send to you." },
] as const;

/** Under a person: their @name, and the one they had until lately. */
const about = (p: Person): string => [p.handle && `@${p.handle}`, wasLine(p)].filter(Boolean).join(" · ");

/** Settings → People: your own @name, who can send to you, the people you always accept, and the blocked list. */
export function PeopleSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [people, setPeople] = useState<PeopleSettings | null>(null);
  const [open, setOpen] = useState<Person | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError("people", loadError);

  const load = useCallback(() => {
    client.call("people").then(
      (p) => {
        setPeople(p);
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
  }, [client]);
  useEffect(load, [load]);

  async function act(f: () => Promise<unknown>, done: string) {
    setError("");
    try {
      await f();
      toast(done);
      load();
    } catch (e) {
      setError(errorText(e));
    }
  }

  if (!people) return ownError ? <Note tone="error">{ownError}</Note> : null;
  // Missing from a server before 0.3.1.
  const sentTo = (people.sent_to as Person[] | undefined) ?? [];
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <Note>{S.people.share}</Note>
      <YourName
        people={people}
        onSaved={(p) => {
          setPeople(p);
          toast(knowsNames(p) ? `You are @${p.handle} now` : "Handle saved");
        }}
        onTakeBack={(handle) => void act(() => client.call("people-set", { body: { handle } }), `You are @${handle} again`)}
      />
      <CellGroup style={{ marginTop: 12 }} testID="who-can-send">
        {WHO.map((w) => (
          <Cell
            key={w.value}
            role="radio"
            title={w.title}
            sub={w.help}
            checked={people.who_can_send === w.value}
            onPress={() =>
              people.who_can_send !== w.value && void act(() => client.call("people-set", { body: { who_can_send: w.value } }), "Saved")
            }
          />
        ))}
      </CellGroup>
      <MentionSettings />
      <SectionLabel>{S.sharing.acceptAlways}</SectionLabel>
      <CellGroup testID="people">
        {people.contacts.map((p) => (
          <Cell key={p.id} title={personLabel(p)} sub={about(p)} chevron onPress={() => setOpen(p)} />
        ))}
        {!people.contacts.length ? <Cell title="No one yet" sub="Choose “Always accept” on a share request." /> : null}
      </CellGroup>
      {sentTo.length > 0 && (
        <>
          <SectionLabel>You sent to</SectionLabel>
          <CellGroup>
            {sentTo.map((p) => (
              <Cell key={p.id} title={personLabel(p)} sub={about(p)} chevron onPress={() => setOpen(p)} />
            ))}
          </CellGroup>
        </>
      )}
      {people.blocked.length > 0 && (
        <>
          <SectionLabel>Blocked</SectionLabel>
          <CellGroup>
            {people.blocked.map((p) => (
              <Cell
                key={p.id}
                title={personLabel(p)}
                right={
                  <LinkButton
                    label="Unblock"
                    accessibilityLabel={`Unblock ${personLabel(p)}`}
                    onPress={() => void act(() => client.call("person-unblock", { params: { id: p.id } }), `Unblocked ${personLabel(p)}`)}
                  />
                }
              />
            ))}
          </CellGroup>
        </>
      )}
      {error ? <Note tone="error">{error}</Note> : null}
      <PersonSheet
        person={open}
        onClose={() => {
          setOpen(null);
          load();
        }}
      />
    </View>
  );
}

/** One person: what you sent each other, Always accept and Block. */
function PersonSheet(props: { person: Person | null; onClose: () => void }) {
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
    <Sheet visible title={personLabel(p)} onClose={props.onClose} testID="person-sheet">
      <Text style={[styles.hint, { color: colors.muted }]}>{[about(p), p.server].filter(Boolean).join(" · ")}</Text>
      <SectionLabel inSheet>{`You sent ${first}`}</SectionLabel>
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
          <Cell
            tone="danger"
            title={`Take back all ${sent.length}`}
            onPress={() =>
              void act(() => client.call("person-take-back", { params: { id: p.id } }), `Took back ${sent.length} from ${first}`)
            }
          />
        ) : null}
        {page && !sent.length ? <Cell title="Nothing." /> : null}
      </CellGroup>
      <SectionLabel inSheet>{`${first} sent you`}</SectionLabel>
      <CellGroup>
        {(page?.received ?? []).map((x) => (
          <Cell key={x.id} title={x.title || "A shared artifact"} sub={x.state === "pending" ? "Waiting for your OK" : x.state} />
        ))}
        {page && !page.received.length ? <Cell title="Nothing." /> : null}
      </CellGroup>
      <CellGroup>
        <SheetItem
          kind="switch"
          label="Always accept"
          hint="Off: each share waits for your OK."
          checked={!!page?.always}
          onPress={() =>
            void act(
              () => client.call(page?.always ? "person-always-remove" : "person-always", { params: { id: p.id } }),
              page?.always ? `${first}'s next share will ask first` : `${first} can share with you directly`,
            )
          }
        />
        <SheetItem
          danger
          label={`Block ${first}`}
          onPress={() =>
            void act(() => client.call("person-block", { params: { id: p.id } }), `Blocked ${first}. What they sent you is removed`, true)
          }
        />
      </CellGroup>
      {error ? <Note tone="error">{error}</Note> : null}
      <Text style={[styles.hint, { color: colors.muted }]}>Removing takes it back from now on. They may have seen it already.</Text>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
