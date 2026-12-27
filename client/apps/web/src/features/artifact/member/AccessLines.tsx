import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { AccessSign } from "../../../app/AccessSign.tsx";
import "./accessLines.css";

interface Props {
  /** Which agents read it, e.g. "Only you"; nothing where the page doesn't say. */
  readers?: string;
  /** Who can open it, you too. */
  count: number;
  /** Who was invited and can't open it yet. */
  invited: number;
  onReaders: () => void;
  onPeople: () => void;
}

/** Under the title of your own artifact: who can read it. Once people are in, it says so of the agents alone. The people, and who was invited, stand beside it. */
export function AccessLines({ readers, count, invited, onReaders, onPeople }: Props) {
  const people = count > 1;
  return (
    <div className="cz-access-lines">
      {readers && (
        <button type="button" className="cz-access-line" onClick={onReaders}>
          <AccessSign words={readers} size={16} />
          <span>
            {S.member.readBy(readers, people)}
            <b>{readers}</b>
          </span>
          <Icon name="chev" size={16} />
        </button>
      )}
      {(people || invited > 0) && (
        <button type="button" className="cz-access-line cz-access-people" onClick={onPeople}>
          <Icon name="people" size={16} />
          <span>
            <b>{S.member.others(count, invited)}</b>
          </span>
          <Icon name="chev" size={16} />
        </button>
      )}
    </div>
  );
}
