import { topLine, type Membership } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import "./memberLine.css";

/** At the top of somebody else's artifact, where your own says who can read it: whose it is, what you may do and how many are in it. */
export function MemberLine({ member, count = 1, onOpen }: { member: Membership; count?: number; onOpen: () => void }) {
  const { whose, may } = topLine(member);
  return (
    <button type="button" className="cz-access-line cz-member-line" onClick={onOpen}>
      <Icon name="people" size={16} />
      <span>
        <b>{whose}</b> <span>{`· ${may}`}</span>
        {count > 1 && (
          <>
            {" "}
            <span>{`· ${S.member.count(count)}`}</span>
          </>
        )}
      </span>
      <Icon name="chev" size={16} />
    </button>
  );
}
