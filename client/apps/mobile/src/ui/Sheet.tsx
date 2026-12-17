import type { ReactNode } from "react";
import { Modal, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";

/**
 * A bottom sheet: every menu and dialog on phones and tablets (plan §5.2).
 * The scrim and Android Back close it; screen readers stay inside it.
 */
export function Sheet(props: { visible: boolean; title: string; onClose: () => void; children: ReactNode; testID?: string }) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  return (
    <Modal visible={props.visible} transparent animationType="slide" onRequestClose={props.onClose} statusBarTranslucent>
      <View style={styles.root}>
        <Pressable
          style={[StyleSheet.absoluteFill, { backgroundColor: colors.scrim }]}
          onPress={props.onClose}
          accessibilityLabel="Close"
          accessibilityRole="button"
        />
        <View
          testID={props.testID}
          accessibilityViewIsModal
          style={[styles.sheet, { backgroundColor: colors.sheet, paddingBottom: insets.bottom + 12, borderColor: colors.line }]}
        >
          <View style={[styles.grab, { backgroundColor: colors.lineStrong }]} accessibilityElementsHidden importantForAccessibility="no" />
          <Text accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
            {props.title}
          </Text>
          <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.body}>
            {props.children}
          </ScrollView>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, justifyContent: "flex-end" },
  sheet: {
    maxHeight: "88%",
    borderTopLeftRadius: 6,
    borderTopRightRadius: 6,
    borderWidth: StyleSheet.hairlineWidth,
    alignSelf: "center",
    width: "100%",
    maxWidth: 640,
  },
  grab: { alignSelf: "center", width: 36, height: 4, borderRadius: 2, marginTop: 8 },
  title: { fontFamily: MONO, fontSize: 15, fontWeight: "700", paddingHorizontal: 16, paddingTop: 12, paddingBottom: 8 },
  body: { paddingHorizontal: 12, paddingBottom: 8, gap: 2 },
});
