/** Ask only for the owner's outstanding decisions. The roster is already watched by the artifact page. */
import { useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { heardHas, mentionsChanged, mentionPeople, type Names } from "@cadenza/app-state";
import type { ArtifactSharing, MentionQuestion, SharedWith } from "@cadenza/app-transport/api";
import { navigate, useSearch } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { ApiError } from "@cadenza/app-transport";
import { MentionPerson, MentionsFailed } from "../../sharing/index.ts";
import type { Member } from "../member/useMembership.ts";
import { MentionAsk } from "./MentionAsk.tsx";
import { useMissedNotice } from "./useMissedNotice.ts";
import { useMentionRoster } from "./useMentionRoster.ts";
import { lightNames } from "./lightNames.ts";
import "./mentions.css";

export default function Mentions({
  id,
  column,
  hasRoster,
  member,
  roster: known,
  names,
  onAgent,
  refresh: ask,
}: {
  id: string;
  hasRoster: boolean;
  /** The note editor owns its DOM. There we show only the owner’s own prompts. */
  column?: RefObject<HTMLDivElement | null>;
  member?: Member;
  roster?: Pick<ArtifactSharing, "people" | "links">;
  names: Names;
  onAgent?: (asked: boolean) => void;
  refresh: () => void;
}) {
  const { client, onChange } = useServices();
  const [questions, setQuestions] = useState<MentionQuestion[]>();
  const [failed, setFailed] = useState(false);
  const again = useRef<() => void>(undefined);
  const [open, setOpen] = useState<SharedWith>();
  const search = useSearch();
  const extra = useMentionRoster(id, !hasRoster && !heardHas(client, "share"));
  const refresh = hasRoster ? ask : extra.refresh;
  const roster = hasRoster ? known : extra.data;
  const owner = hasRoster ? !member : extra.data?.role === "owner";
  const ready = hasRoster || !!extra.data;
  useEffect(() => {
    if (!ready) return;
    let latest = 0;
    let waiting: MentionQuestion[] = [];
    const load = async () => {
      const mine = ++latest;
      try {
        // Only owners may see the excerpts. A member can check support through their own setting instead.
        if (!owner && hasRoster && !(await client.call("settings-mentions")).level) return;
        const items = owner ? (await client.call("mention-questions", { params: { id } })).items : [];
        if (mine === latest) {
          onAgent?.(items.some((item) => item.by_kind === "agent"));
          waiting = items;
          setQuestions(items);
          setFailed(false);
        }
      } catch (e) {
        if (mine !== latest) return;
        const missing = e instanceof ApiError && e.status === 404;
        // Through an outage the questions stay; only an older server has none.
        if (missing) setQuestions(undefined);
        setFailed(!missing);
      }
    };
    void load();
    again.current = () => void load();
    const stop = onChange((e) => {
      if (!e || (owner && mentionsChanged(e, id, waiting))) void load();
    });
    return () => {
      latest++;
      stop();
    };
  }, [client, id, onChange, owner, ready, hasRoster, onAgent]);
  const people = useMemo(() => {
    const from = member?.owner ?? (!hasRoster ? extra.data?.owner : undefined);
    return mentionPeople(member?.people ?? roster?.people, owner ? undefined : from);
  }, [member, roster, hasRoster, extra.data, owner]);
  const enabled = ready && !!questions;
  useEffect(() => {
    if (enabled && column?.current && people.size) return lightNames(column.current, people, setOpen);
  }, [column, enabled, people]);
  useMissedNotice(questions);
  if (ready && owner && failed && !questions) return <MentionsFailed onRetry={() => again.current?.()} />;
  if (!ready || !questions) return null;
  const requested = owner && new URLSearchParams(search).get("person");
  const current = open
    ? people.get(open.person?.handle ?? "")
    : requested && Array.from(people.values()).find((p) => p.person?.id === requested);
  const close = () => {
    setOpen(undefined);
    if (!requested) return;
    const rest = new URLSearchParams(search);
    rest.delete("person");
    navigate(location.pathname + (rest.size ? `?${rest}` : ""), { replace: true });
  };
  return (
    <>
      {owner &&
        questions
          .filter((q) => column || q.by_kind === "owner")
          .map((q) => (
            <MentionAsk
              key={q.person.id}
              id={id}
              question={q}
              names={names}
              people={roster?.people}
              done={() => {
                setQuestions((old) => old?.filter((item) => item.person.id !== q.person.id));
                refresh();
              }}
            />
          ))}
      {current && (!open || current.person?.id === open.person?.id) && (
        <MentionPerson id={id} person={current} links={owner ? roster?.links : undefined} refresh={refresh} onClose={close} />
      )}
    </>
  );
}
