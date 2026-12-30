import { useState, type ReactNode } from "react";
import { type GestureResponderEvent, Platform, Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from "react-native";
import { Title } from "./Title";
import { initialWindowMetrics, useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { KeepRoom } from "./KeepRoom";
import { SheetModal } from "./SheetModal";
import { SheetScroll, useSheetScroller } from "./sheetScroll";
import { useSheetOpen } from "./sheetsOpen";
import { readFirst } from "./spoken";
import { useKeyboardTop } from "./useKeyboardHeight";
import { useLargeText, useTextScale, useVeryLargeText } from "./useLargeText";
import { useOpeningTap } from "./useOpeningTap";

/**
 * A bottom sheet: every menu and dialog on phones and tablets. The scrim, ×
 * and Android Back close it; screen readers stay inside it. The footer stays in sight under what scrolls, for the
 * button of a sheet too tall to show it beside the keyboard. Very large text would leave no line to write in between
 * the two: then the footer scrolls with the rest.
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
  /** A sheet that can shrink while open waits for the last finger to lift. */
  onTouching?: (touching: boolean) => void;
  /** Android's scrollbar stays in sight, for a sheet that may look finished where it is cut off. */
  scrollbar?: boolean;
  /** A sheet of the settings: no grip and no ×, for a button in the footer closes it. Without a footer × comes with large text. */
  plain?: boolean;
  /** Every title it can have while it is open: the tallest keeps its room, so nothing under it moves. */
  titleRoom?: string[];
  testID?: string;
}) {
  const { colors } = useTheme();
  // A step's title can be the question its button answers: large text shows it whole.
  const large = useLargeText();
  // Large text can leave nothing to tap beside the sheet.
  const cross = !props.plain || (large && !props.footer);
  const titleStyle = [styles.title, props.plain && styles.plainTitle];
  const insets = useSafeAreaInsets();
  // Inside a Modal the provider can report no top inset on iOS: fall back to the window's own,
  // so a tall sheet stops below the status bar.
  const top = Math.max(insets.top, initialWindowMetrics?.insets.top ?? 0, Platform.OS === "ios" ? 44 : 0);
  // A Modal doesn't resize for the keyboard: ride above it so fields and buttons stay in sight.
  const keyboard = useKeyboardTop();
  const room = useWindowDimensions().height - keyboard;
  const scale = useTextScale();
  const tight = useVeryLargeText() && keyboard > 0 && room < TIGHT * scale;
  // If two lines of title leave no line to write in, the title scrolls with the field.
  const short = tight && room - top < SHORT + (2 * TITLE + WRITE) * scale;
  const lines = props.plain ? undefined : large && props.onBack && !tight ? 5 : 2;
  const head = (
    <View style={[styles.head, props.plain && styles.plainHead, short && styles.inBody]}>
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
      <View style={styles.titleBox}>
        <KeepRoom
          ghosts={(props.titleRoom ?? []).map((t) => (
            <Title key={t} style={titleStyle}>
              {t}
            </Title>
          ))}
        >
          <Title nativeID={props.titleId} accessibilityRole="header" numberOfLines={lines} style={[titleStyle, { color: colors.text }]}>
            {props.title}
          </Title>
        </KeepRoom>
      </View>
      {cross ? (
        <Pressable
          testID="sheet-close"
          accessibilityRole="button"
          accessibilityLabel="Close"
          onPress={props.onClose}
          style={({ pressed }) => [styles.x, { backgroundColor: pressed ? colors.surface : "transparent" }]}
        >
          <Icon name="close" size={22} color={colors.text} />
        </Pressable>
      ) : props.footer ? null : (
        <SpokenClose onClose={props.onClose} />
      )}
    </View>
  );
  const footer = props.footer ? (
    <View style={[styles.footer, props.plain && styles.plainFooter, tight && styles.inBody]}>{props.footer}</View>
  ) : null;
  const { show, scroller, content } = useSheetScroller(props.screen);
  useSheetOpen(props.visible);
  // On iOS it may have waited for the sheet before it.
  const [opened, setOpened] = useState(0);
  const touch = props.onTouching ? (e: GestureResponderEvent) => props.onTouching?.(e.nativeEvent.touches.length > 0) : undefined;
  const opening = useOpeningTap(props.visible && `${opened} ${props.step}`);
  return (
    <SheetModal
      onShow={props.onShow}
      visible={props.visible}
      transparent
      animationType="slide"
      onRequestClose={props.onBack ?? props.onClose}
      onClose={props.onClose}
      onOpening={() => setOpened((n) => n + 1)}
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
          onTouchStart={touch}
          onTouchEnd={touch}
          onTouchCancel={touch}
          accessibilityViewIsModal
          style={[
            styles.sheet,
            { backgroundColor: props.plain ? colors.bg : colors.sheet, paddingBottom: keyboard ? 8 : insets.bottom + 8 },
            props.clear && { borderColor: colors.line, borderTopWidth: 1, borderLeftWidth: 1, borderRightWidth: 1 },
          ]}
        >
          {props.plain || short ? null : (
            <View style={styles.grab} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
              <View style={[styles.bar, { backgroundColor: colors.lineStrong }]} />
            </View>
          )}
          {short ? null : head}
          <ScrollView
            key={props.screen}
            {...scroller}
            testID={props.testID ? `${props.testID}-scroll` : undefined}
            keyboardShouldPersistTaps="handled"
            persistentScrollbar={props.scrollbar}
          >
            <View
              ref={content}
              testID={props.testID ? `${props.testID}-body` : undefined}
              collapsable={false}
              style={[styles.body, props.plain && styles.plainBody, { minHeight: props.minBody }]}
            >
              {short ? head : null}
              <SheetScroll.Provider value={show}>{props.children}</SheetScroll.Provider>
              {tight ? footer : null}
            </View>
          </ScrollView>
          {tight ? null : footer}
        </View>
      </View>
    </SheetModal>
  );
}

/**
 * Close for a screen reader, in a sheet that draws none and has no footer to close it. A finger goes through it to what is
 * there: only the double tap of VoiceOver or TalkBack presses it.
 */
function SpokenClose(props: { onClose: () => void }) {
  return (
    <View
      testID="sheet-close-spoken"
      accessible
      accessibilityRole="button"
      accessibilityLabel="Close"
      onAccessibilityTap={props.onClose}
      // Android's double tap comes as an action. On iOS it would be listed as one more.
      accessibilityActions={Platform.OS === "android" ? [{ name: "activate" }] : undefined}
      onAccessibilityAction={props.onClose}
      pointerEvents="none"
      style={styles.spokenClose}
    />
  );
}

/** Title, footer and a few lines take about this much at 100 % text. */
const TIGHT = 250;
/** What is above and below the title and what scrolls, whatever the size of the text. */
const SHORT = 56;
/** A line of the title and a line you write in at 100 % text. */
const TITLE = 26;
const WRITE = 34;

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
  titleBox: { flex: 1 },
  title: { fontFamily: MONO, fontSize: 20, lineHeight: TITLE, fontWeight: "700", letterSpacing: -0.2, ...readFirst },
  x: { width: 44, height: 44, borderRadius: 22, alignItems: "center", justifyContent: "center" },
  back: { marginLeft: -12 },
  // Starts no higher than the title, which is read first.
  spokenClose: { position: "absolute", top: 18, bottom: 0, right: 8, width: 44 },
  plainHead: { paddingLeft: 20, paddingRight: 20, paddingTop: 18, paddingBottom: 12 },
  plainTitle: { fontSize: 17, lineHeight: 23, letterSpacing: 0 },
  plainBody: { paddingHorizontal: 16, paddingTop: 0, paddingBottom: 0, gap: 12 },
  plainFooter: { paddingHorizontal: 16, paddingTop: 14 },
  footer: { paddingHorizontal: 20, paddingTop: 8, paddingBottom: 8, gap: 10 },
  // What scrolls has room at its sides already.
  inBody: { paddingHorizontal: 0 },
  body: { paddingHorizontal: 20, paddingTop: 4, paddingBottom: 16, gap: 14 },
});
