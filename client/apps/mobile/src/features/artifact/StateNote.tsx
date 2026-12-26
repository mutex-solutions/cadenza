import { StyleSheet } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";

/** Under the head: the source is out of reach, something failed, or a file isn't on the phone. */
export function StateNote({
  offline,
  source,
  error,
  missing,
  retryRequests,
}: {
  offline: boolean;
  source?: string;
  error: string;
  missing: string;
  retryRequests?: () => void;
}) {
  const { colors } = useTheme();
  if (offline)
    return (
      <Text testID="artifact-saved" style={[styles.note, { color: colors.muted }]}>
        Can&apos;t reach {source ?? "the source"}. Showing what was saved.
        {missing ? ` ${missing}` : ""}
      </Text>
    );
  if (error)
    return (
      <>
        <LiveText style={[styles.note, { color: colors.danger }]}>{retryRequests ? S.member.requestsFailed : error}</LiveText>
        {retryRequests && <LinkButton inset label="Try again" onPress={retryRequests} />}
      </>
    );
  if (!missing) return null;
  return (
    <Text testID="artifact-not-saved" style={[styles.note, { color: colors.muted }]}>
      {missing}
    </Text>
  );
}

const styles = StyleSheet.create({ note: { fontFamily: MONO, fontSize: 14, padding: 16 } });
