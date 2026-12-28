/** A connection under way: the code to confirm on the source, then how it ended. */
import { Linking } from "react-native";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { connectionLine, spellCode } from "@cadenza/app-state";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";

export function ConnectSteps({
  conn,
  hosted,
  server,
  failed,
  onCheck,
}: {
  conn: ConnectionStart;
  hosted?: boolean;
  /** Said in Settings, where a source is called a server. */
  server?: boolean;
  /** The last check failed: offer to check again now. */
  failed?: boolean;
  onCheck?: () => void;
}) {
  const one = server ? "server" : "source";
  const there = hosted ? "Cadenza Hosted" : `the ${one}`;
  switch (conn.status) {
    case "pending": {
      const how = (code: string) =>
        `Open ${there}, signed in to the account you want to use, and confirm code ${code}. It works for 10 minutes. Once connected, ${connectionLine(`this ${one}`)}`;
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
      return (
        <Note tone="done">
          Connected. This {one} can now publish on {there}.
        </Note>
      );
    case "denied":
      return <Note tone="error">{hosted ? "Cadenza Hosted" : `The ${one}`} refused the connection.</Note>;
    case "expired":
      return <Note tone="error">The code expired before it was confirmed. Try again.</Note>;
    default:
      return null;
  }
}
