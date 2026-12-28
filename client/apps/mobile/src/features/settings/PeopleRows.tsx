import { useCallback, useEffect, useState } from "react";
import { keptName, knowsNames, personLabel } from "@cadenza/app-state";
import type { PeopleSettings, Person } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { PickSheet } from "../../ui/PickSheet";
import { SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { YourName } from "../names/YourName";
import { MentionsFailed } from "../sharing/MentionsFailed";
import { useAct } from "../sharing/useAct";
import { useMentionLevel } from "../sharing/useMentionLevel";
import { aboutPerson } from "./aboutPerson";
import { PersonSheet } from "./PersonSheet";
import { useLoadError } from "./settingsErrors";

const W = S.phoneSettings;

const WHO = [
  { value: "approve", label: W.anyoneApproved },
  { value: "contacts", label: W.trusted },
  { value: "nobody", label: W.noOne },
] as const;

/** What an agent may give by writing a name. */
const MENTION = [
  { value: "off", label: W.askMe },
  { value: "view", label: W.canView },
  { value: "edit", label: W.canEdit },
] as const;

type Open = "name" | "who" | "mention" | "trusted" | "sent" | "blocked";

const labelOf = (options: readonly { value: string; label: string }[], value: string | undefined) =>
  options.find((o) => o.value === value)?.label;

/** Sharing → People: your @name, who can share with you, whom agents may name, and the people you know here. */
export function PeopleRows() {
  const { client, sync } = useApp();
  const { toast } = useShell();
  const [people, setPeople] = useState<PeopleSettings | null>(null);
  const [open, setOpen] = useState<Open>();
  const [person, setPerson] = useState<Person | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError("people", loadError);
  const mention = useMentionLevel(client, sync);
  const mentioning = useAct(() => {});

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
  const show = (what: Open) => () => {
    setError("");
    setOpen(what);
  };
  const close = () => setOpen(undefined);
  const handle = people.handle || (knowsNames(people) && keptName(people));
  const some = (what: "trusted" | "sent", title: string, list: Person[]) => (
    <SettingRow
      title={title}
      value={list.length ? String(list.length) : W.none}
      chevron={!!list.length}
      onPress={list.length ? show(what) : undefined}
      testID={`row-${what}`}
    />
  );
  const lists = { trusted: [W.trusted, people.contacts], sent: [W.sentTo, sentTo] } as const;
  const listed = open === "trusted" || open === "sent" ? open : undefined;
  return (
    <>
      <SettingLabel>{W.people}</SettingLabel>
      <CellGroup testID="people">
        <SettingRow title={W.atName} value={handle ? `@${handle}` : W.none} chevron onPress={show("name")} testID="row-name" />
        <SettingRow title={W.whoCanShare} value={labelOf(WHO, people.who_can_send)} chevron onPress={show("who")} testID="row-who" />
        {labelOf(MENTION, mention.level) ? (
          <SettingRow
            title={W.agentsMention}
            value={labelOf(MENTION, mention.level)}
            chevron
            onPress={show("mention")}
            testID="row-mention"
          />
        ) : null}
        {some("trusted", W.trusted, people.contacts)}
        {some("sent", W.sentTo, sentTo)}
        {people.blocked.length ? (
          <SettingRow
            title={W.blockedPeople}
            value={String(people.blocked.length)}
            chevron
            onPress={show("blocked")}
            testID="row-blocked"
          />
        ) : null}
      </CellGroup>
      {mention.failed ? <MentionsFailed onRetry={mention.retry} /> : null}
      <YourName
        visible={open === "name"}
        onClose={close}
        people={people}
        error={error}
        onSaved={(p) => {
          setPeople(p);
          toast(knowsNames(p) ? `You're @${p.handle} now` : "@name saved");
        }}
        onTakeBack={(old) => void act(() => client.call("people-set", { body: { handle: old } }), `You're @${old} again`)}
      />
      <PickSheet<string>
        visible={open === "who"}
        title={W.whoCanShare}
        options={WHO}
        value={people.who_can_send}
        onPick={(v) => void act(() => client.call("people-set", { body: { who_can_send: v } }), "Saved")}
        onClose={close}
        error={error}
      />
      <PickSheet<string>
        visible={open === "mention"}
        title={W.agentsMention}
        options={MENTION}
        value={mention.level}
        disabled={mentioning.busy}
        onPick={(level) =>
          void mentioning.run(async () => {
            await client.call("settings-mentions-set", { body: { level } });
            mention.setLevel(level);
          })
        }
        onClose={close}
        error={mentioning.error}
      >
        {mention.allowed.length ? (
          <>
            <SettingLabel>{S.sharing.mentionAllowed}</SettingLabel>
            <CellGroup>
              {mention.allowed.map(({ id, handle: at, name }) => (
                <Cell
                  key={id}
                  title={name || `@${at}`}
                  sub={name ? `@${at}` : undefined}
                  right={
                    <LinkButton
                      label={S.sharing.mentionForget}
                      accessibilityLabel={`Ask again for @${at}`}
                      disabled={mentioning.busy}
                      onPress={() =>
                        void mentioning.run(async () => {
                          await client.call("settings-mentions-set", { body: { forget: id } });
                          mention.forget(id);
                        })
                      }
                    />
                  }
                />
              ))}
            </CellGroup>
          </>
        ) : null}
      </PickSheet>
      <SettingSheet visible={!!listed} title={listed ? lists[listed][0] : ""} onClose={close} testID="people-sheet">
        <CellGroup>
          {(listed ? lists[listed][1] : []).map((p) => (
            <Cell
              key={p.id}
              title={personLabel(p)}
              sub={aboutPerson(p)}
              chevron
              onPress={() => {
                close();
                setPerson(p);
              }}
            />
          ))}
        </CellGroup>
      </SettingSheet>
      <SettingSheet visible={open === "blocked" && !!people.blocked.length} title={W.blockedPeople} onClose={close} testID="blocked-sheet">
        <CellGroup>
          {people.blocked.map((p) => (
            <SettingRow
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
        {error ? <Note tone="error">{error}</Note> : null}
      </SettingSheet>
      <PersonSheet
        person={person}
        onClose={() => {
          setPerson(null);
          load();
        }}
      />
    </>
  );
}
