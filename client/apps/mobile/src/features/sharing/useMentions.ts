/** Read decisions only for an original the source confirmed is yours. Reuse the roster the heading already watches. */
import { createContext, useEffect, useMemo, useRef, useState } from "react";
import {
  heardHas,
  membershipOf,
  watchSharing,
  type SharingWatch,
  watchMembership,
  mentionPeople,
  mentionsChanged,
  type WhoIsIn,
  type Membership,
} from "@cadenza/app-state";
import { ApiError, type Client, type SyncEngine } from "@cadenza/app-transport";
import { useMentionLevel } from "./useMentionLevel";
import type { MentionQuestion, SharedWith } from "@cadenza/app-transport/api";

interface Source {
  client: Client;
  sync: SyncEngine;
}
interface Read {
  id: string;
  client: Client;
  owner: boolean;
  questions: MentionQuestion[];
  ask: () => Promise<void>;
}
interface Lit {
  names: Record<string, string>;
  open: (handle: string) => void;
}
export const LitContext = createContext<Lit | undefined>(undefined);

type Roster = Pick<Partial<WhoIsIn>, "count" | "roster"> & { member?: Membership & { people?: SharedWith[] } };

interface Heard {
  id: string;
  client: Client;
  now?: Partial<WhoIsIn>;
}

/** Keep a confirmed roster through an outage, but not a refusal or a switch to another note or source. */
function missed(client: Client, id: string, error: unknown) {
  const transient = !(error instanceof ApiError) || error.offline || error.rateLimited || error.status >= 500;
  return (old?: Heard) => (transient && old?.client === client && old.id === id ? old : { client, id });
}

/** Through an outage the questions stay; only an older server has none. */
const hasNone = (error: unknown) => error instanceof ApiError && error.status === 404;

function needsProbe(client: Client) {
  return heardHas(client, "member-agents") || heardHas(client, "give") || heardHas(client, "mentions");
}

export function useNoteMentions(source?: Source, id?: string) {
  const [heard, set] = useState<Heard>();
  const client = source?.client,
    sync = source?.sync;
  const again = useRef<() => void>(undefined);
  useEffect(() => {
    if (!client || !sync || !id) return;
    const watch = watchMembership(
      { client, id, onChange: sync.onChange },
      (now) => {
        // A server already known to lack both features has no roster to render.
        if (now.count === undefined && heardHas(client, "share") === false && !needsProbe(client)) set(undefined);
        else set({ id, client, now });
      },
      (error) => set(missed(client, id, error)),
    );
    again.current = watch.ask;
    return watch.stop;
  }, [client, id, sync]);
  const current = heard && heard.client === client && heard.id === id ? heard : undefined;
  const mentions = useMentions(source, id, current?.now ?? {}, () => again.current?.());
  return { ...mentions, failed: mentions.failed || (!!current && !current.now) };
}

/** Some sources already resolve names but do not yet advertise sharing. Probe the setting, not the words. */
function useMentionRoster(client: Client | undefined, sync: SyncEngine | undefined, id: string | undefined) {
  const { level, failed, unsupported } = useMentionLevel(id ? client : undefined, sync);
  const [read, set] = useState<Heard>();
  const watch = useRef<SharingWatch>(undefined);
  useEffect(() => {
    if (!id || !client || !sync || !level) return;
    const current = watchSharing(
      { client, id, onChange: sync.onChange },
      { loaded: (data) => set({ client, id, now: membershipOf(client, data) }), failed: (error) => set(missed(client, id, error)) },
    );
    watch.current = current;
    return () => {
      current.stop();
      watch.current = undefined;
    };
  }, [client, sync, id, level]);
  const current = level && read && read.id === id && read.client === client ? read : undefined;
  return { data: current?.now, failed: failed || (!!current && !current.now), unsupported, refresh: () => void watch.current?.reload() };
}

export function useMentions(source: Source | undefined, id: string | undefined, initial: Roster, refresh: () => void) {
  const [read, set] = useState<Read>();
  const [unread, miss] = useState<Pick<Read, "id" | "client" | "ask">>();
  const [selected, select] = useState<{ handle: string; person: string; id: string; client: Client }>();
  const client = source?.client,
    sync = source?.sync;
  const legacy = client && heardHas(client, "share") === false;
  const probe = legacy && needsProbe(client);
  const extra = useMentionRoster(client, sync, initial.count === undefined && probe ? id : undefined);
  const { count, member, roster } = extra.data ?? initial;
  const owner = !member;
  const known = count !== undefined;
  const supported = !!extra.data;
  const from = member?.owner;
  const peopleHere = member?.people ?? roster?.people;
  const reload = supported ? extra.refresh : refresh;
  useEffect(() => {
    if (!id || !client || !sync || !known) return;
    let request = 0;
    let waiting: MentionQuestion[] = [];
    const ask = async () => {
      if (request < 0) return;
      const mine = ++request;
      try {
        const questions = owner
          ? (await client.call("mention-questions", { params: { id } })).items
          : supported || (await client.call("settings-mentions")).level
            ? []
            : undefined;
        if (request === mine) {
          waiting = questions ?? [];
          set(questions ? { client, id, owner, questions, ask } : undefined);
          miss(undefined);
        }
      } catch (error) {
        if (request !== mine) return;
        if (hasNone(error)) set(undefined);
        miss(hasNone(error) ? undefined : { client, id, ask });
      }
    };
    void ask();
    const stop = sync.onChange((e) => {
      if (!e || (owner && mentionsChanged(e, id, waiting))) void ask();
    });
    return () => {
      request = -1;
      stop();
    };
  }, [client, sync, id, owner, known, supported]);
  const data = known && read && read.client === client && read.id === id && read.owner === owner ? read : undefined;
  const people = useMemo(() => mentionPeople(peopleHere, from), [peopleHere, from]);
  const lit = useMemo(() => {
    if (!data || !people.size) return;
    return {
      names: Object.fromEntries(Array.from(people, ([name, p]) => [name, p.state])),
      open(handle: string) {
        const person = people.get(handle)?.person;
        if (person) select({ handle, person: person.id, id: data.id, client: data.client });
      },
    };
  }, [people, data]);
  const current = data && selected && selected.client === client && selected.id === id ? people.get(selected.handle) : undefined;
  const person = current?.person?.id === selected?.person ? current : undefined;
  return {
    count: extra.unsupported || (legacy && !probe) ? 1 : count,
    failed: extra.failed,
    lit,
    data,
    unread: owner && !data && unread && unread.client === client && unread.id === id ? () => void unread.ask() : undefined,
    person,
    roster,
    refresh: reload,
    close: () => select(undefined),
    answered: (person: string) => {
      set((old) => (old && old.ask === data?.ask ? { ...old, questions: old.questions.filter((q) => q.person.id !== person) } : old));
      void data?.ask();
      reload();
    },
  };
}
export type Mentions = ReturnType<typeof useMentions>;
