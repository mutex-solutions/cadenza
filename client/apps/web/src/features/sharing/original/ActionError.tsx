/** What went wrong with a press. While Share already says that the server doesn't answer, it isn't said a second time. */
import { createContext, useContext, useState } from "react";
import { unanswered } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";

/** Share itself says now that there is no answer, with Try again. */
export const SaysLost = createContext(false);

export function ActionError({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const lost = useContext(SaysLost);
  // It stays away when the answers are back: then it is old news.
  const [said, setSaid] = useState<unknown>(null);
  if (lost && said !== error && unanswered(error)) setSaid(error);
  return <ErrorText error={error === said ? null : error} onRetry={onRetry} />;
}
