/** Share → Public pages: one line and one word of state for each, those anybody can open first. */
import {
  pageLine,
  pagePlace,
  pageState,
  pageStateLabels,
  pageTitle,
  publicPages,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Icon } from "@cadenza/ui-web";
import { Arrow, Cell } from "./Cell.tsx";
import { CopyAddress } from "./CopyAddress.tsx";

export function PagesView({
  here,
  data,
  onOpen,
  onNew,
}: {
  here: ShareSource;
  data: ShareCopies;
  onOpen: (id: string) => void;
  onNew: () => void;
}) {
  const { active, shut } = publicPages(data.copies);
  const row = (c: SentCopy) => {
    const title = pageTitle(c, pagePlace(c, here, data.hosts));
    const state = pageState(c);
    const copies = state === "active" && !!c.link;
    return (
      <li key={c.id} className="share-page">
        <Cell line={title} more={pageLine(c)} apart={copies} onOpen={() => onOpen(c.id)}>
          {state !== "active" && <span className="share-state">{pageStateLabels[state]}</span>}
        </Cell>
        {copies && c.link && (
          <>
            <CopyAddress link={c.link} label={`Copy the link of ${title}`} />
            <Arrow />
          </>
        )}
      </li>
    );
  };
  return (
    <>
      {active.length > 0 && (
        <section aria-labelledby="share-active">
          <h3 id="share-active" className="share-state" data-on="">
            {pageStateLabels.active}
          </h3>
          <ul className="cell-g">{active.map(row)}</ul>
        </section>
      )}
      {shut.length > 0 && (
        <section aria-labelledby="share-shut">
          <h3 id="share-shut" className="share-lbl">
            Not active
          </h3>
          <ul className="cell-g">{shut.map(row)}</ul>
        </section>
      )}
      <div className="cell-g">
        <button type="button" className="cell add" onClick={onNew}>
          <Icon name="plus" size={18} />
          New page
        </button>
      </div>
    </>
  );
}
