/** A connection under way: the code to confirm on the source, then how it ended. */
import { Linking } from "react-native";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { connectionLine } from "@cadenza/app-state";
import { spellCode } from "../../lib/text";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";

export function ConnectSteps({
  conn,
  hosted,
  failed,
  onCheck,
}: {
  conn: ConnectionStart;
  hosted?: boolean;
  /** The last check failed: offer to check again now. */
  failed?: boolean;
  onCheck?: () => void;
}) {
  const there = hosted ? "Cadenza Hosted" : "the source";
  switch (conn.status) {
    case "pending": {
      const how = (code: string) =>
        `Open ${there}, signed in to the account you want to use, and confirm code ${code}. It works for 10 minutes. Once connected, ${connectionLine("this source")}`;
      return (
        <>
          <Note accessibilityLabel={how(spellCode(conn.code))}>{how(conn.code)}</Note>
          <Button
            title={`Open ${there} to confirm`}
            kind="primary"
            onPress={() => void Linking.openURL(conn.confirm_url)}
            testID="connect-open"
          />
          {failed && onCheck ? <Button title="Check again" onPress={onCheck} testID="connect-check" /> : null}
        </>
      );
    }
    case "connected":
      return <Note tone="done">Connected. Public links from this source can now go to {there}.</Note>;
    case "denied":
      return <Note tone="error">{hosted ? "Cadenza Hosted" : "The source"} refused the connection.</Note>;
    case "expired":
      return <Note tone="error">The code expired before it was confirmed. Try again.</Note>;
    default:
      return null;
  }
}
