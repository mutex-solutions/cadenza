/** A source you could connect to make public links: pressing it runs the code flow right in the sheet. */
import { useState } from "react";
import { StyleSheet, View } from "react-native";
import type { ShareRow } from "@cadenza/app-state";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { ConnectAddress } from "./ConnectAddress";
import { ConnectSteps } from "./ConnectSteps";
import { ShareDest } from "./ShareDest";
import { HOSTED_WEB_URL, useConnect } from "./useConnect";

export function ConnectDest(props: { row: Extract<ShareRow, { kind: "connect" }>; onConnected: () => void; pollMs: number }) {
  const { row } = props;
  const { conn, hosted, start, busy, error, failed, ended, checkAgain, reset } = useConnect(props.onConnected, props.pollMs);
  const [typing, setTyping] = useState(false);
  const testID = row.hosted ? "share-connect-hosted" : "share-connect-source";
  const startOver = () => {
    reset();
    setTyping(false);
  };
  if (conn) {
    return (
      <ShareDest icon="plus" title={row.title} address={row.address} testID={testID}>
        {ended ? null : <ConnectSteps conn={conn} hosted={hosted} failed={failed} onCheck={checkAgain} />}
        {error ? <Note tone="error">{error}</Note> : null}
        <View style={styles.acts}>
          <LinkButton
            label={ended ? "Start again" : conn.status === "pending" ? "Cancel" : conn.status === "connected" ? "Done" : "Try again"}
            onPress={startOver}
          />
        </View>
      </ShareDest>
    );
  }
  if (typing) {
    return (
      <ShareDest icon="plus" title={row.title} line={row.line} testID={testID}>
        <ConnectAddress busy={busy} error={error} onStart={(to) => void start(to)} />
        <View style={styles.acts}>
          <LinkButton label="Cancel" onPress={startOver} />
        </View>
      </ShareDest>
    );
  }
  return (
    <ShareDest
      icon="plus"
      lead={row.lead}
      title={row.title}
      address={row.address}
      line={row.line}
      disabled={busy}
      onPress={() => (row.hosted ? void start(HOSTED_WEB_URL) : setTyping(true))}
      testID={testID}
    >
      {error ? <Note tone="error">{error}</Note> : null}
    </ShareDest>
  );
}

const styles = StyleSheet.create({
  acts: { flexDirection: "row", marginVertical: -6 },
});
