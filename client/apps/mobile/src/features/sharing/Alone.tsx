/** A home server has room for one person. Share says so where people would be typed, with the servers to connect instead. */
import { StyleSheet } from "react-native";
import { aloneRows, type ShareCopies, type ShareSource } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { ConnectDest } from "./ConnectDest";

export interface AloneProps {
  here: ShareSource;
  hosts: ShareCopies["hosts"];
  onConnected: () => void;
  pollMs: number;
}

export function Alone({ here, hosts, onConnected, pollMs }: AloneProps) {
  const { colors } = useTheme();
  return (
    <>
      <Text testID="share-alone" style={[styles.line, { color: colors.text2 }]}>
        {S.shareOriginal.alone(here.name, S.shareOriginal.inWebApp)}
      </Text>
      {aloneRows(here, hosts).map((r) => (
        <ConnectDest key={r.hosted ? "hosted" : "another"} row={r} onConnected={onConnected} pollMs={pollMs} />
      ))}
    </>
  );
}

const styles = StyleSheet.create({ line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 } });
