// The parts of the library's list: a group's heading, a session with its rows and Show more.
import { useEffect, useRef, type ReactNode, type RefObject } from "react";
import { agentLabel, BOX_ROWS, repoName, type Section, type SessionBlock } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { StartIcon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SessionHead } from "./SessionHead.tsx";
import { WaitLine } from "./WaitLine.tsx";

export interface GroupHeadProps {
  section: Section;
  compact: boolean;
  /** The headings by date: smaller, and they don't fold. */
  byDate: boolean;
  /** A CLI's state, once known. */
  machine?: { online: boolean; text: string };
  /** Folding by hand; none while a filter or search narrows the list. */
  fold?: { shut: boolean; toggle: () => void };
}

export function GroupHead({ section: sec, compact, byDate, machine, fold }: GroupHeadProps) {
  if (byDate) {
    const icon = sec.kind === "d:need" ? "needs" : sec.kind === "starred" ? "star" : undefined;
    return (
      <h2 className={`dh${icon ? ` ${icon}` : ""}`}>
        {icon && <StartIcon name={icon} size={14} filled={icon === "star"} />}
        {sec.title}
      </h2>
    );
  }
  if (sec.kind === "starred")
    return (
      <h2 className="mach star-h">
        <StartIcon name="star" size={14} filled />
        {sec.title}
      </h2>
    );
  const cli = sec.kind.startsWith("m:");
  const words = (
    <>
      {machine && <i className={`mdot${machine.online ? " on" : ""}`} aria-hidden="true" />}
      <span className="fold-title">{sec.title}</span>
      {machine && (
        <span className={`note mstate${machine.online ? " on" : ""}`}>
          {compact ? (machine.online ? "online" : "offline") : machine.text}
        </span>
      )}
      {sec.note && (cli || !compact || !sec.waits) && <span className="note">{sec.note}</span>}
      {sec.waits && <WaitLine waits={sec.waits} total={!cli} />}
    </>
  );
  return (
    <h2 className="mach">
      {fold ? (
        <button type="button" className="fold" aria-expanded={!fold.shut} onClick={fold.toggle}>
          <StartIcon name="chev" size={14} />
          {words}
        </button>
      ) : (
        words
      )}
    </h2>
  );
}

interface MoreProps {
  box: string;
  /** How many show now. */
  shown: number;
  more: number;
  fewer: boolean;
  /** How many there are in all, when only the filter Needs you lists every one. */
  all?: number;
  /** What the buttons belong to, for screen readers: "Claude Code shop-web". */
  where: string;
  currentId?: string;
  /** What the rows sit in, and which of its elements are the rows. */
  list: RefObject<HTMLElement | null>;
  rows: string;
}

/** Turns the filter Needs you on, for every source, and goes to it: the rows start anew under it. */
function useShowAll(at: RefObject<HTMLElement | null>): () => void {
  const { homeLibrary } = useServices();
  return () => {
    const chip = at.current?.closest(".lib-main, .sidebar")?.querySelector<HTMLElement>(".chip.need");
    homeLibrary.setFilters((f) => ({ ...f, need: true }));
    chip?.focus();
  };
}

/** Show 5 more, in place, and Show fewer; at the end of what is here, Show all. Focus goes to the first new row, or stays at the button. */
export function More({ box, shown, more, fewer, all, where, currentId, list, rows }: MoreProps) {
  const { library } = useServices();
  const buttons = useRef<HTMLDivElement>(null);
  const was = useRef<number>(undefined);
  const showAll = useShowAll(buttons);
  useEffect(() => {
    const before = was.current;
    if (before === undefined || before === shown) return;
    was.current = undefined;
    if (shown > before) return list.current?.querySelectorAll<HTMLElement>(rows)[before]?.focus({ preventScroll: true });
    buttons.current?.querySelector("button")?.focus({ preventScroll: true });
    buttons.current?.scrollIntoView?.({ block: "nearest" });
  }, [shown, list, rows]);
  if (!more && !fewer && !all) return null;
  const button = (words: string, act: () => void) => (
    <button
      type="button"
      className="linkbtn"
      aria-label={S.library.showIn(words, where)}
      onClick={() => {
        was.current = shown;
        act();
      }}
    >
      {words}
    </button>
  );
  return (
    <div ref={buttons} className="box-more">
      {more > 0 && button(S.library.showMore(more), () => void library.openBox(box, shown + BOX_ROWS))}
      {!!all && button(S.library.showAll(all), showAll)}
      {fewer && button(S.library.showFewer, () => library.closeBox(box, currentId))}
    </div>
  );
}

export interface PartProps {
  /** The group's title. */
  where: string;
  /** `said`: what the headings above the row say. */
  row: (item: LibraryItem, said: string) => ReactNode;
  currentId?: string;
  now: number;
}

/** One session, or a group's plain rows. */
export function Block({ block: b, where, row, currentId, now }: PartProps & { block: SessionBlock }) {
  const list = useRef<HTMLUListElement>(null);
  const repo = b.head?.repo && repoName(b.head.repo);
  const name = b.head ? [agentLabel(b.head.agent), repo].filter(Boolean).join(" ") : where;
  const shut = b.old && !b.open;
  const rows = [...b.items, ...(b.pins ?? [])];
  return (
    <div className="sess">
      {b.head && <SessionHead block={b} head={b.head} now={now} />}
      {rows.length > 0 && (
        <ul ref={list} className="group">
          {rows.map((it) => row(it, `${where}\n${repo ?? ""}`))}
        </ul>
      )}
      {!shut && (
        <More
          box={b.key}
          shown={b.items.length}
          more={b.more}
          fewer={b.fewer}
          all={b.all}
          where={name}
          currentId={currentId}
          list={list}
          rows="[data-row]"
        />
      )}
    </div>
  );
}
