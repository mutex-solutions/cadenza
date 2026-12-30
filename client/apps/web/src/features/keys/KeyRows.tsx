/** Rows of requests: what is in use, all of them, and the group in the library. */
import type { KnownRow } from "@cadenza/app-state/keys/known";
import { rowFace, type KeyRowFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, Icon, type IconName } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { broken, letters } from "./KeyHead.tsx";
import { Meter } from "./KeyReceipt.tsx";
import { requestPath } from "./places.ts";
import "./keys.css";

const ICONS: Record<KeyRowFace["icon"], IconName> = { time: "clock", command: "prompt", site: "globe", computer: "machine" };

/** use: what is in use, with its time left and Stop. */
export function KeyRows({
  rows,
  now,
  use,
  stopping,
  onStop,
}: {
  rows: readonly KnownRow[];
  now: number;
  use?: boolean;
  stopping?: string;
  onStop?: (id: string) => void;
}) {
  return (
    <ul className="key-rows">
      {rows.map((known) => {
        const face = rowFace(known, now, use);
        return (
          <li key={face.id}>
            <Link to={requestPath(face.id)} className="key-open">
              <span className={`key-ic${face.icon === "time" ? " t" : ""}`}>
                <Icon name={ICONS[face.icon]} size={18} />
              </span>
              <span className="key-tx">
                <b style={letters(face.title.text)}>{broken(face.title.text)}</b>
                <small className={face.title.before ? "all" : "cut"}>{face.about}</small>
                {use && face.share !== undefined && <Meter share={face.share} />}
                <small className={face.hot ? "hot" : undefined}>{face.end}</small>
              </span>
            </Link>
            {use && face.stop && onStop && (
              <Button small busy={stopping === face.id} aria-label={face.stopLabel} onClick={() => onStop(face.id)}>
                {agentKeys.receipt.stop}
              </Button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
