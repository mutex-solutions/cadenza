/** Only the owner sees an excerpt or can invite the person it names. */
import { S } from "@cadenza/strings";
import { useState } from "react";
import { Sheet } from "../../ui/Sheet";
import { LinkButton } from "../../ui/LinkButton";
import { View } from "react-native";
import type { Session } from "@cadenza/app-transport/api";
import { agentLabel, personLabel } from "@cadenza/app-state";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { MentionsFailed } from "./MentionsFailed";
import { useAct } from "./useAct";
import type { Mentions } from "./useMentions";

export function MentionQuestions({
  mentions,
  sessionOf,
  compact,
}: {
  mentions: Mentions;
  compact?: boolean;
  sessionOf?: (id: string) => Session | undefined;
}) {
  const { data, answered } = mentions;
  const [open, toggle] = useState(false);
  const act = useAct(() => {});
  const [pressed, press] = useState("");
  if (mentions.unread) return <MentionsFailed inset onRetry={mentions.unread} />;
  if (!data?.questions.length) return null;
  // remember: the card said that Allow is for later mentions too.
  const decide = (person: string, allow: boolean, remember?: boolean) => {
    press(person);
    void act.run(async () => {
      await data.client.call("mention-decide", { params: { id: data.id, person }, body: { allow, ...(remember && { remember }) } });
      answered(person);
    });
  };
  const questions = (
    <View style={{ paddingHorizontal: 16, gap: 8 }}>
      {data.questions.map(({ person, by_kind, by_id, excerpt, remember, level }) => {
        const session = sessionOf?.(by_id);
        const editor = mentions.roster?.people.find((p) => p.person?.id === by_id)?.person;
        const own = by_kind === "owner";
        const who = own
          ? "You"
          : by_kind === "agent"
            ? session
              ? agentLabel(session.agent)
              : "Your agent"
            : editor
              ? personLabel(editor)
              : "An editor";
        return (
          <View key={person.id} style={{ gap: 6 }}>
            <Note tone="strong">{own ? S.sharing.mentionNotInvited(person.handle) : S.sharing.mentionWants(who, person.handle)}</Note>
            <Note>{S.sharing.mentionPerson(personLabel(person), person.server)}</Note>
            {person.looks_like ? <Note tone="strong">Looks like @{person.looks_like}</Note> : null}
            <Note>{S.sharing.mentionQuote(who, excerpt)}</Note>
            <Note>{S.sharing.mentionAccess(by_kind === "agent")}</Note>
            {remember ? <Note>{S.sharing.mentionRemember(level)}</Note> : null}
            {act.error && pressed === person.id ? <Note tone="error">{act.error}</Note> : null}
            <Button
              kind="primary"
              title={own ? S.shareOriginal.invite : "Allow"}
              disabled={act.busy}
              onPress={() => decide(person.id, true, remember)}
            />
            <Button title={own ? "Not now" : "Don't allow"} disabled={act.busy} onPress={() => decide(person.id, false)} />
          </View>
        );
      })}
    </View>
  );
  if (!compact) return questions;
  return (
    <>
      <LinkButton label="Review mentions" onPress={() => toggle(true)} />
      <Sheet title="Mentions" visible={open} onClose={() => toggle(false)}>
        {questions}
      </Sheet>
    </>
  );
}
