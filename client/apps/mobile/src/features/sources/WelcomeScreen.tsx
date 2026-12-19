import { ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { Fermata } from "../../ui/Fermata";
import { Message } from "../../ui/Message";
import { OptionCard } from "../../ui/OptionCard";
import { TextLink } from "../../ui/TextLink";

/**
 * The first screen (R43): the mark, one line on what Cadenza is, two ways
 * in (your own server, or the hosted one) and a quiet "Do it later". Nothing
 * here touches the network, so the phone asks for local network access only
 * once the person chooses to look for their server.
 */
export function WelcomeScreen(props: {
  onConnect: () => void;
  onHosted: () => void;
  onLater: () => void;
  /** The hosted option is checking its server. */
  busy?: boolean;
  error?: string;
}) {
  const { colors } = useTheme();
  return (
    <ScrollView style={{ backgroundColor: colors.bg }} contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
      <View style={styles.head}>
        <Fermata />
        <Text accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
          {S.onboarding.welcome}
        </Text>
        <Text style={[styles.pitch, { color: colors.text2 }]}>{S.onboarding.pitch}</Text>
      </View>
      <View style={styles.options}>
        <OptionCard
          testID="welcome-connect"
          icon="server"
          title={S.onboarding.connect}
          hint={S.onboarding.connectHint}
          disabled={props.busy}
          onPress={props.onConnect}
        />
        <OptionCard
          testID="welcome-hosted"
          icon="globe"
          title={S.onboarding.hosted}
          hint={S.onboarding.hostedHint}
          busy={props.busy}
          onPress={props.onHosted}
        />
        {props.error ? <Message kind="error">{props.error}</Message> : null}
      </View>
      <TextLink testID="welcome-later" label={S.onboarding.later} onPress={props.onLater} />
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  wrap: { flexGrow: 1, justifyContent: "center", padding: 20, gap: 24, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  head: { alignItems: "center", gap: 12 },
  h1: { fontFamily: MONO, fontSize: 22, fontWeight: "700", textAlign: "center" },
  pitch: { fontFamily: MONO, fontSize: 14, lineHeight: 20, textAlign: "center" },
  options: { gap: 10 },
});
