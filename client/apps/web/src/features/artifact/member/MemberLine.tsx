import { topLine, type Membership } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";
import "./memberLine.css";

/** At the top of somebody else's artifact, where your own says who can read it: whose it is, what you may do. */
export function MemberLine({ member, onOpen }: { member: Membership; onOpen: () => void }) {
  const { whose, may } = topLine(member);
  return (
    <button type="button" className="cz-access-line cz-member-line" onClick={onOpen}>
      <Icon name="people" size={16} />
      <span>
        <b>{whose}</b>
        {"\u00a0· "}
        <span>{may}</span>
      </span>
      <Icon name="chev" size={16} />
    </button>
  );
}
