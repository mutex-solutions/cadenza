/**
 * The one screen after signing up: the @name the server keeps for you. You are signed in already, so every way out
 * leads on: Continue, Not now, Back, closing the tab, and whatever the server answers.
 */
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { madeFrom, NameChoice } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { AuthPage, Button } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { breakAtDots } from "./breakAtDots.tsx";
import { NameInput } from "./NameInput.tsx";

export function NameScreen({ people, owner, onDone }: { people: PeopleSettings; owner: boolean; onDone: () => void }) {
  const { client } = useServices();
  const [choice] = useState(() => new NameChoice(client, people));
  const s = useSyncExternalStore(choice.subscribe, choice.getState);
  const title = useRef<HTMLHeadingElement>(null);
  const done = useRef(onDone);
  done.current = onDone;
  useLayoutEffect(() => {
    // Back must work from the first paint, before passive effects run.
    history.pushState({}, "");
    const back = () => done.current();
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);
  useEffect(() => {
    title.current?.focus();
    // Shown once for an account: a reload, or another browser, opens the library.
    client.call("people-set", { body: { handle_seen: true } }).catch(() => undefined);
  }, [client]);
  useEffect(() => {
    if (s.done) done.current();
  }, [s.done]);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void choice.save();
  };
  return (
    <AuthPage title={S.names.title} heading={title}>
      <p className="auth-lede">{owner ? S.names.introOwner : S.names.intro}</p>
      <form className="name-form" onSubmit={submit} noValidate>
        <NameInput
          label={S.names.label}
          state={s}
          hint={!s.unsaved && madeFrom(people, s.typed)}
          onType={(t) => choice.type(t)}
          onPick={(n) => choice.pick(n)}
        />
        {s.unsaved && (
          <p className="name-unsaved" role="alert">
            {!s.unsure && <b>{S.names.couldntSave}</b>} {breakAtDots(s.unsaved)}
          </p>
        )}
        <Button variant="pri" block type="submit" busy={s.busy}>
          {s.unsaved ? S.names.again : S.names.go}
        </Button>
        <Button block onClick={onDone}>
          {s.unsaved ? S.names.goOn : S.names.notNow}
        </Button>
      </form>
    </AuthPage>
  );
}
