import type { ReactNode } from "react";
import { Modal, Platform, Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { initialWindowMetrics, useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { SheetScroll, useSheetScroller } from "./sheetScroll";
import { useSheetOpen } from "./sheetsOpen";
import { useKeyboardTop } from "./useKeyboardHeight";
import { useLargeText } from "./useLargeText";
import { useOpeningTap } from "./useOpeningTap";

/**
 * A bottom sheet: every menu and dialog on phones and tablets. The scrim, ×
 * and Android Back close it; screen readers stay inside it. The footer stays in sight under what scrolls, for the
 * button of a sheet too tall to show it beside the keyboard.
 */
export function Sheet(props: {
  visible: boolean;
  /** A native picker can only open after the sheet is on screen. */
  onShow?: () => void;
  title: string;
  /** The title's nativeID, for a field the title names. */
  titleId?: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  /** For a step inside the sheet: a button before the title, and Android's Back, go one step back instead of closing it. */
  onBack?: () => void;
  /** Names what the sheet shows now, when a press in it puts other buttons in the place of the one pressed. */
  step?: string;
  /** Leaves what is above it in its own colors: the words are about something to be seen there. */
  clear?: boolean;
  /** Names the screen in the sheet: another one starts at its top, wherever the one before was scrolled to. */
  screen?: string;
  /** The least height of what scrolls, for a sheet whose words come later: it does not jump up when they do. */
  minBody?: number;
  testID?: string;
}) {
  const { colors } = useTheme();
  // A step's title can be the question its button answers: large text shows it whole.
  const lines = useLargeText() && props.onBack ? 5 : 2;
  const insets = useSafeAreaInsets();
  // Inside a Modal the provider can report no top inset on iOS: fall back to the window's own,
  // so a tall sheet stops below the status bar.
  const top = Math.max(insets.top, initialWindowMetrics?.insets.top ?? 0, Platform.OS === "ios" ? 44 : 0);
  // A Modal doesn't resize for the keyboard: ride above it so fields and buttons stay in sight.
  const keyboard = useKeyboardTop();
  const { show, scroller, content } = useSheetScroller(props.screen);
  useSheetOpen(props.visible);
  const opening = useOpeningTap(props.visible && (props.step ?? true));
  return (
    <Modal
      onShow={props.onShow}
      visible={props.visible}
      transparent
      animationType="slide"
      onRequestClose={props.onBack ?? props.onClose}
      statusBarTranslucent
    >
      <View
        testID={props.testID ? `${props.testID}-root` : undefined}
        style={[styles.root, { paddingTop: top + 12, paddingBottom: keyboard }]}
        {...opening}
      >
        <Pressable
          style={[StyleSheet.absoluteFill, { backgroundColor: props.clear ? "transparent" : colors.scrim }]}
          onPress={props.onClose}
          // × and Back do the same: a screen reader would land on this one first, before the sheet's title.
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
          testID="sheet-scrim"
        />
        <View
          testID={props.testID}
          accessibilityViewIsModal
          style={[
            styles.sheet,
            { backgroundColor: colors.sheet, paddingBottom: keyboard ? 8 : insets.bottom + 8 },
            props.clear && { borderColor: colors.line, borderTopWidth: 1, borderLeftWidth: 1, borderRightWidth: 1 },
          ]}
        >
          <View style={styles.grab} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
            <View style={[styles.bar, { backgroundColor: colors.lineStrong }]} />
          </View>
          <View style={styles.head}>
            {props.onBack ? (
              <Pressable
                testID="sheet-back"
                accessibilityRole="button"
                accessibilityLabel="Back"
                onPress={props.onBack}
                style={({ pressed }) => [styles.x, styles.back, { backgroundColor: pressed ? colors.surface : "transparent" }]}
              >
                <Icon name="back" size={22} color={colors.text} />
              </Pressable>
            ) : null}
            <Text nativeID={props.titleId} accessibilityRole="header" numberOfLines={lines} style={[styles.title, { color: colors.text }]}>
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
            key={props.screen}
            {...scroller}
            testID={props.testID ? `${props.testID}-scroll` : undefined}
            keyboardShouldPersistTaps="handled"
          >
            <View
              ref={content}
              testID={props.testID ? `${props.testID}-body` : undefined}
              collapsable={false}
              style={[styles.body, { minHeight: props.minBody }]}
            >
              <SheetScroll.Provider value={show}>{props.children}</SheetScroll.Provider>
            </View>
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
  back: { marginLeft: -12 },
  footer: { paddingHorizontal: 20, paddingTop: 8, paddingBottom: 8, gap: 10 },
  body: { paddingHorizontal: 20, paddingTop: 4, paddingBottom: 16, gap: 14 },
});
