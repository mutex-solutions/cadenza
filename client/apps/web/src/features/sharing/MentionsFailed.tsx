/** A question or setting that could not be read is said in its place: an empty page would mean nothing waits. */
import { S } from "@cadenza/strings";

export function MentionsFailed({ onRetry, look = ["cz-hint", "cz-link"] }: { onRetry: () => void; look?: [line: string, link: string] }) {
  return (
    <p className={look[0]} role="status">
      {S.sharing.mentionsFailed}{" "}
      <button type="button" className={look[1]} onClick={onRetry}>
        Try again
      </button>
    </p>
  );
}
