/** Who can see it: the people first, those only invited among them, then one row each for the other ways it is out. */
import {
  personCopies,
  personKey,
  publicPages,
  pagesCount,
  copiesSentCount,
  roleLabel,
  sharedName,
  sharedPersonLine,
  shareLinks,
} from "@cadenza/app-state";
import type { ArtifactSharing, SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Cell } from "../Cell.tsx";
import type { Shared } from "../shared.ts";

const W = S.shareOriginal;

export interface WhoOpens {
  person: (key: string) => void;
  links: () => void;
  pages: () => void;
  copies: () => void;
}

export function WhoView({
  data,
  what,
  copies = [],
  opens,
}: {
  data: ArtifactSharing;
  what: Pick<Shared, "agents" | "onDialog">;
  copies?: SentCopy[];
  /** Only for its owner; somebody it is shared with sees the people and changes nothing. */
  opens?: WhoOpens;
}) {
  const pages = publicPages(copies);
  const sent = personCopies(copies);
  const { onDialog } = what;
  return (
    <>
      <ul className="cell-g" aria-label="People">
        <li>
          <Cell
            line={opens ? W.you : sharedName({ person: data.owner, role: "", state: "in" })}
            more={data.owner.handle && `@${data.owner.handle}`}
          >
            <span className="share-may">{W.owner}</span>
          </Cell>
        </li>
        {data.people.map((p, i) => {
          const key = personKey(p);
          return (
            <li key={key || i}>
              <Cell line={sharedName(p)} more={sharedPersonLine(p, data.links)} onOpen={opens && key ? () => opens.person(key) : undefined}>
                <span className="share-may">{roleLabel(p.role)}</span>
              </Cell>
            </li>
          );
        })}
      </ul>
      {opens && (
        <div className="cell-g">
          <Cell line={W.links} more={data.links.length ? pagesCount(shareLinks(data.links)) : W.noLinks} onOpen={opens.links} />
          {pages.active.length + pages.shut.length > 0 && <Cell line="Public pages" more={pagesCount(pages)} onOpen={opens.pages} />}
          {sent.length > 0 && <Cell line="Copies sent" more={copiesSentCount(sent)} onOpen={opens.copies} />}
          {onDialog && what.agents && (
            <Cell line="Agents" more={what.agents === S.library.onlyYou ? W.noAgent : what.agents} onOpen={() => onDialog("who")} />
          )}
          {onDialog && <Cell line="Trace" more="Who did what, and when" onOpen={() => onDialog("trace")} />}
        </div>
      )}
    </>
  );
}
