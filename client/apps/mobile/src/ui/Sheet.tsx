import { useLayoutEffect, useRef, type ReactNode } from "react";
import { Modal, Platform, Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { initialWindowMetrics, useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { useKeyboardHeight } from "./useKeyboardHeight";

/** How long after it opens a sheet takes no touch, in ms: a double tap's second tap comes within 300 of the first. */
const OPENING_TAP = 400;

/**
 * A bottom sheet: every menu and dialog on phones and tablets. The scrim, ×
 * and Android Back close it; screen readers stay inside it. The footer stays in sight under what scrolls, for the
 * button of a sheet too tall to show it beside the keyboard.
 */
export function Sheet(props: {
  visible: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  testID?: string;
}) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  // Inside a Modal the provider can report no top inset on iOS: fall back to the window's own,
  // so a tall sheet stops below the status bar.
  const top = Math.max(insets.top, initialWindowMetrics?.insets.top ?? 0, Platform.OS === "ios" ? 44 : 0);
  // A Modal doesn't resize for the keyboard: ride above it so fields and buttons stay in sight.
  const keyboard = useKeyboardHeight();
  const opened = useRef(0);
  useLayoutEffect(() => {
    if (props.visible) opened.current = Date.now();
  }, [props.visible]);
  return (
    <Modal visible={props.visible} transparent animationType="slide" onRequestClose={props.onClose} statusBarTranslucent>
      <View
        testID={props.testID ? `${props.testID}-root` : undefined}
        style={[styles.root, { paddingTop: top + 12, paddingBottom: keyboard }]}
        // The second tap of a double tap would close the sheet, or press a button nobody has read. A screen reader's
        // press doesn't come this way.
        onStartShouldSetResponderCapture={() => Date.now() - opened.current < OPENING_TAP}
      >
        <Pressable
          style={[StyleSheet.absoluteFill, { backgroundColor: colors.scrim }]}
          onPress={props.onClose}
          // × and Back do the same: a screen reader would land on this one first, before the sheet's title.
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
          testID="sheet-scrim"
        />
        <View
          testID={props.testID}
          accessibilityViewIsModal
          style={[styles.sheet, { backgroundColor: colors.sheet, paddingBottom: keyboard ? 8 : insets.bottom + 8 }]}
        >
          <View style={styles.grab} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
            <View style={[styles.bar, { backgroundColor: colors.lineStrong }]} />
          </View>
          <View style={styles.head}>
            <Text accessibilityRole="header" numberOfLines={2} style={[styles.title, { color: colors.text }]}>
              {props.title}
            </Text>
            <Pressable
              testID="sheet-close"
              accessibilityRole="button"
              accessibilityLabel="Close"
              onPress={props.onClose}
              style={({ pressed }) => [styles.x, { backgroundColor: pressed ? colors.surface : "transparent" }]}
            >
              <Icon name="close" size={22} color={colors.text} />
            </Pressable>
          </View>
          <ScrollView
            testID={props.testID ? `${props.testID}-scroll` : undefined}
            keyboardShouldPersistTaps="handled"
            contentContainerStyle={styles.body}
          >
            {props.children}
          </ScrollView>
          {props.footer ? <View style={styles.footer}>{props.footer}</View> : null}
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, justifyContent: "flex-end" },
  sheet: {
    maxHeight: "100%",
    borderTopLeftRadius: 22,
    borderTopRightRadius: 22,
    alignSelf: "center",
    width: "100%",
    maxWidth: 560,
    shadowColor: "#000",
    shadowOpacity: 0.4,
    shadowRadius: 25,
    shadowOffset: { width: 0, height: 18 },
    elevation: 12,
  },
  grab: { height: 26, alignItems: "center", justifyContent: "center" },
  bar: { width: 38, height: 5, borderRadius: 3 },
  head: { flexDirection: "row", alignItems: "center", gap: 8, paddingLeft: 20, paddingRight: 16, paddingBottom: 10 },
  title: { flex: 1, fontFamily: MONO, fontSize: 20, lineHeight: 26, fontWeight: "700", letterSpacing: -0.2 },
  x: { width: 44, height: 44, borderRadius: 22, alignItems: "center", justifyContent: "center" },
  footer: { paddingHorizontal: 20, paddingTop: 8, paddingBottom: 8, gap: 10 },
  body: { paddingHorizontal: 20, paddingTop: 4, paddingBottom: 16, gap: 14 },
});
