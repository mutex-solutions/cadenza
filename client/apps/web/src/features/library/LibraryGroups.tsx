// The parts of the library's list: a group's heading, a session with its rows, the old sessions' line and Show more.
import { useEffect, useRef, type ReactNode, type RefObject } from "react";
import { agentLabel, BOX_ROWS, repoName, type OlderSessions, type Section, type SessionBlock } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SessionHead } from "./SessionHead.tsx";
import { WaitLine } from "./WaitLine.tsx";

export interface GroupHeadProps {
  section: Section;
  compact: boolean;
  /** A CLI's state, once known. */
  machine?: { online: boolean; text: string };
  /** Folding by hand; none while a filter or search narrows the list. */
  fold?: { shut: boolean; toggle: () => void };
}

export function GroupHead({ section: sec, compact, machine, fold }: GroupHeadProps) {
  if (sec.kind === "starred")
    return (
      <h2 className="mach star-h">
        <Icon name="star" size={14} filled />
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
          <Icon name="chev" size={14} />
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
  /** What the buttons belong to, for screen readers: "Claude Code shop-web". */
  where: string;
  currentId?: string;
  /** What the rows sit in, and which of its elements are the rows. */
  list: RefObject<HTMLElement | null>;
  rows: string;
}

/** Show 5 more, in place, and Show fewer. Focus goes to the first new row, or stays at the button. */
function More({ box, shown, more, fewer, where, currentId, list, rows }: MoreProps) {
  const { library } = useServices();
  const buttons = useRef<HTMLDivElement>(null);
  const was = useRef<number>(undefined);
  useEffect(() => {
    const before = was.current;
    if (before === undefined || before === shown) return;
    was.current = undefined;
    if (shown > before) return list.current?.querySelectorAll<HTMLElement>(rows)[before]?.focus({ preventScroll: true });
    buttons.current?.querySelector("button")?.focus({ preventScroll: true });
    buttons.current?.scrollIntoView?.({ block: "nearest" });
  }, [shown, list, rows]);
  if (!more && !fewer) return null;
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
      {fewer && button(S.library.showFewer, () => library.closeBox(box, currentId))}
    </div>
  );
}

interface PartProps {
  /** The group's title. */
  where: string;
  row: (item: LibraryItem, agentInHeading: boolean) => ReactNode;
  currentId?: string;
  now: number;
}

/** One session, or a group's plain rows. */
export function Block({ block: b, where, row, currentId, now }: PartProps & { block: SessionBlock }) {
  const list = useRef<HTMLUListElement>(null);
  const name = b.head ? [agentLabel(b.head.agent), b.head.repo && repoName(b.head.repo)].filter(Boolean).join(" ") : where;
  const shut = b.old && !b.open;
  const rows = [...b.items, ...(b.pins ?? [])];
  return (
    <div className="sess">
      {b.head && <SessionHead block={b} head={b.head} now={now} />}
      {rows.length > 0 && (
        <ul ref={list} className="group">
          {rows.map((it) => row(it, !!b.head))}
        </ul>
      )}
      {!shut && (
        <More
          box={b.key}
          shown={b.items.length}
          more={b.more}
          fewer={b.fewer}
          where={name}
          currentId={currentId}
          list={list}
          rows="[data-row]"
        />
      )}
    </div>
  );
}

/** A CLI's old sessions under one line, which opens in place. */
export function Older({ older, ...part }: PartProps & { older: OlderSessions }) {
  const { library } = useServices();
  const list = useRef<HTMLDivElement>(null);
  return (
    <div className="older">
      <button type="button" className="older-h" aria-expanded={older.open} onClick={() => library.toggleBox(older.key)}>
        <Icon name="chev" size={14} />
        <span>
          {S.library.olderSessions} · {older.count}
          <WaitLine waits={older.waits} total={false} lead=" · " />
        </span>
      </button>
      {older.open && (
        <div ref={list}>
          {older.blocks.map((b) => (
            <Block key={b.key} block={b} {...part} />
          ))}
          <More
            box={older.key}
            shown={older.blocks.length}
            more={older.more}
            fewer={older.fewer}
            where={`${S.library.olderSessions}, ${part.where}`}
            currentId={part.currentId}
            list={list}
            rows=".sess-fold"
          />
        </div>
      )}
      {older.pins.length > 0 && <ul className="group">{older.pins.map((it) => part.row(it, false))}</ul>}
    </div>
  );
}
