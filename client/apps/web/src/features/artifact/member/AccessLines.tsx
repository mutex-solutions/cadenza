import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import "./accessLines.css";

interface Props {
  /** Which agents read it, e.g. "Only you"; nothing where the page doesn't say. */
  readers?: string;
  /** Who can open it, you too. */
  count: number;
  onReaders: () => void;
  onPeople: () => void;
}

/** Under the title of your own artifact: who can read it. Once people are in, it says so of the agents alone, with the people beside it. */
export function AccessLines({ readers, count, onReaders, onPeople }: Props) {
  const people = count > 1;
  return (
    <div className="cz-access-lines">
      {readers && (
        <button type="button" className="cz-access-line" onClick={onReaders}>
          <Icon name="lock" size={16} />
          <span>
            {people ? S.member.agents : S.member.readBy} <b>{readers}</b>
          </span>
          <Icon name="chev" size={16} />
        </button>
      )}
      {people && (
        <button type="button" className="cz-access-line" onClick={onPeople}>
          <Icon name="people" size={16} />
          <span>
            <b>{S.member.count(count)}</b>
          </span>
          <Icon name="chev" size={16} />
        </button>
      )}
    </div>
  );
}
