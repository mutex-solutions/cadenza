/** The link to an artifact on your own server, with Copy link. */
import { Icon } from "@cadenza/ui-web";
import { LinkRow } from "./LinkRow.tsx";

export function OwnLink({ link }: { link: string }) {
  return (
    <div className="cz-dest">
      <div className="cz-dest-h">
        <span className="ico" aria-hidden="true">
          <Icon name="link" size={19} />
        </span>
        <span className="tx">
          <b>Link on your server</b>
          <small>Only you can open it: it needs your sign-in, and your server must be reachable, like at home or on your VPN.</small>
        </span>
      </div>
      <LinkRow link={link} focusFirst />
    </div>
  );
}
