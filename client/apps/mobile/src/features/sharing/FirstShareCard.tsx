/** Before an artifact is first shared: what people will see of it, and whether a password seems to be in it. It forbids nothing. */
import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { firstShareWords, neverShared } from "@cadenza/app-state";
import type { ArtifactSharing, FirstShare } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";

type First = FirstShare | "failed" | undefined;

export interface BeforeFirst {
  /** Once shown, what is read before the first share stays in place while the first goes out. */
  isFirst: boolean;
  /** Undefined while it is looked for, when nothing may go out yet. */
  first: First;
}

/** sharing: once it is known, and only where it can be shared. */
export function useFirstShare(id: string, sharing: ArtifactSharing | undefined): BeforeFirst {
  const { client } = useApp();
  const [isFirst, setIsFirst] = useState(false);
  if (!isFirst && sharing && neverShared(sharing)) setIsFirst(true);
  const [first, setFirst] = useState<First>();
  useEffect(() => {
    if (!isFirst) return;
    let live = true;
    client.call("first-share", { params: { id } }).then(
      (f) => live && setFirst(f),
      () => live && setFirst("failed"),
    );
    return () => void (live = false);
  }, [client, id, isFirst]);
  return { isFirst, first };
}

export function FirstShareCard({ first, kind, onLook }: { first: First; kind?: string; onLook: () => void }) {
  const { colors } = useTheme();
  const words = firstShareWords(first, kind);
  return (
    <View testID="first-share" style={[styles.card, { backgroundColor: colors.warnSoft }]}>
      <Text style={[styles.line, { color: colors.text }]}>
        <Text style={[styles.lead, { color: colors.warn }]}>{words.lead}</Text> {words.all}
      </Text>
      <LiveText
        testID="first-share-check"
        style={[styles.line, words.warn && styles.lead, { color: words.warn ? colors.text : colors.text2 }]}
      >
        {words.check}
      </LiveText>
      <LinkButton label={S.shareOriginal.look} onPress={onLook} testID="first-share-look" />
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderRadius: 12, paddingHorizontal: 12, paddingTop: 10, gap: 6 },
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  lead: { fontWeight: "700" },
});
