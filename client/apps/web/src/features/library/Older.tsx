import { useRef } from "react";
import type { OlderSessions } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Block, More, type PartProps } from "./LibraryGroups.tsx";
import { WaitLine } from "./WaitLine.tsx";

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
      {older.pins.length > 0 && <ul className="group">{older.pins.map((it) => part.row(it, part.where))}</ul>}
    </div>
  );
}
