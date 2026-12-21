/** The top of a Share card: an icon, the place's name with its address, and one line under it. Only the name is full-size text. */
import type { ReactNode } from "react";
import { Icon } from "@cadenza/ui-web";

export function DestHead({
  icon,
  lead,
  title,
  address,
  lineId,
  last,
  children,
}: {
  icon: "link" | "globe" | "people" | "plus";
  /** A few words over the name saying what the card is for. */
  lead?: string;
  title: string;
  address?: string;
  /** An id for the line, when a button around the card names itself and is described by it. */
  lineId?: string;
  /** The place used last on this browser. */
  last?: boolean;
  children?: ReactNode;
}) {
  return (
    <div className="cz-dest-h">
      <span className="ico" aria-hidden="true">
        <Icon name={icon} size={19} />
      </span>
      <span className="tx">
        {lead ? <small className="share-lead">{lead}</small> : null}
        <span className="share-name">
          <b>{title}</b>
          {address ? <small className="mono">{address}</small> : null}
          {last ? <small className="share-last">Last used</small> : null}
        </span>
        {children ? <small id={lineId}>{children}</small> : null}
      </span>
    </div>
  );
}
