/** The links to an artifact: one line and one word of state for each, those that let people in first. */
import { shareLinkLabels, shareLinkLine, shareLinks, shareLinkState, shareLinkTitle } from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { Arrow, Cell } from "../Cell.tsx";
import { CopyLink } from "./CopyLink.tsx";

const W = S.shareOriginal;

export function LinksView({ data, onOpen, onNew }: { data: ArtifactSharing; onOpen: (id: string) => void; onNew: () => void }) {
  const { active, shut } = shareLinks(data.links);
  const row = (l: ShareLink) => {
    const state = shareLinkState(l);
    const title = shareLinkTitle(l);
    const open = !data.taken_down && state === "active";
    return (
      <li key={l.id} className="share-page">
        <Cell line={title} more={shareLinkLine(l, data.people)} apart={open} onOpen={() => onOpen(l.id)}>
          {!open && <span className="share-state">{shareLinkLabels[state]}</span>}
        </Cell>
        {open && (
          <>
            <CopyLink id={l.id} label={`Copy ${title}`} />
            <Arrow />
          </>
        )}
      </li>
    );
  };
  return (
    <>
      {!data.links.length && <p className="dlg-hint">{W.noLinks}</p>}
      {active.length > 0 && (
        <section aria-labelledby="links-active">
          <h3 id="links-active" className="share-state" data-on="">
            {W.active}
          </h3>
          <ul className="cell-g">{active.map(row)}</ul>
        </section>
      )}
      {shut.length > 0 && (
        <section aria-labelledby="links-shut">
          <h3 id="links-shut" className="share-lbl">
            {W.notActive}
          </h3>
          <ul className="cell-g">{shut.map(row)}</ul>
        </section>
      )}
      {data.taken_down ? (
        <p className="dlg-hint">{W.takenDown}</p>
      ) : (
        <div className="cell-g">
          <button type="button" className="cell add" onClick={onNew}>
            <Icon name="plus" size={18} />
            {W.newLink}
          </button>
        </div>
      )}
    </>
  );
}
