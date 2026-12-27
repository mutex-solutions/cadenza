/** A pending mention gives no access until the owner explicitly allows the invitation. */
import { S } from "@cadenza/strings";
import { agentLabel, personLabel, type Names } from "@cadenza/app-state";
import type { MentionQuestion, SharedWith } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";

/** Where the notice about a question out of sight leads. */
export const mentionAskId = (person: string) => `mention-ask-${person}`;

export function MentionAsk({
  id,
  question,
  names,
  people,
  done,
}: {
  id: string;
  question: MentionQuestion;
  names: Names;
  people?: SharedWith[];
  done: () => void;
}) {
  const { client } = useServices();
  const { person, by_id, by_kind, excerpt } = question;
  const agent = names.sessions.find((s) => s.id === by_id);
  const editor = people?.find((p) => p.person?.id === by_id)?.person;
  const own = by_kind === "owner";
  const who = own
    ? "You"
    : by_kind === "agent"
      ? agent
        ? agentLabel(agent.agent)
        : "Your agent"
      : editor
        ? personLabel(editor)
        : "An editor";
  const title = own ? S.sharing.mentionNotInvited(person.handle) : S.sharing.mentionWants(who, person.handle);
  const decide = useAction(async (allow: boolean) => {
    // Said on this card, so Allow means it too.
    const remember = allow && question.remember;
    await client.call("mention-decide", { params: { id, person: person.id }, body: { allow, ...(remember && { remember }) } });
    done();
  });
  return (
    <section id={mentionAskId(person.id)} tabIndex={-1} className="cz-ask req cz-mention-ask" aria-label={title}>
      <p className="cz-rq">
        <b>{title}</b>
      </p>
      <p>{S.sharing.mentionPerson(personLabel(person), person.server)}</p>
      {person.looks_like && <p>Looks like @{person.looks_like}</p>}
      <blockquote className="cz-why">{S.sharing.mentionQuote(who, excerpt)}</blockquote>
      <p className="cz-hint">{S.sharing.mentionAccess(by_kind === "agent")}</p>
      {question.remember && <p className="cz-hint">{S.sharing.mentionRemember(question.level)}</p>}
      <ErrorText error={decide.error} />
      <div className="cz-send two">
        <button type="button" className="cz-btn" disabled={decide.busy} onClick={() => void decide.run(false)}>
          {own ? "Not now" : "Don't allow"}
        </button>
        <button type="button" className="cz-btn primary" disabled={decide.busy} onClick={() => void decide.run(true)}>
          {own ? S.shareOriginal.invite : "Allow"}
        </button>
      </div>
    </section>
  );
}
