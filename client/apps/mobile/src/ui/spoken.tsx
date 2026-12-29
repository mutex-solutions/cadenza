/**
 * Results a screen reader says by itself, one way on each phone: Android speaks a live region, iOS has none and is
 * asked to say the words.
 */
import { Children, useEffect, useRef, type ComponentProps, type ReactNode } from "react";
import { AccessibilityInfo, Platform } from "react-native";
import { Text } from "./Text";

const words = (children: ReactNode): string =>
  Children.toArray(children)
    .filter((c) => typeof c === "string" || typeof c === "number")
    .join("");

/**
 * For words with a button beside them. VoiceOver reads what starts higher first, and a button is taller than a line of
 * words: this lets the words start higher too, and moves nothing.
 */
export const readFirst = { paddingVertical: 14, marginVertical: -14 };

/** For a mark whose meaning is in words beside it: a screen reader passes over it. */
export const notRead = { accessible: false, accessibilityElementsHidden: true, importantForAccessibility: "no-hide-descendants" } as const;

/** Says new words with VoiceOver. For a box with accessibilityLiveRegion; a line of text is a LiveText. `onAndroid`: TalkBack too, for a box
 * that is no live region. */
export function useSpokenOnIOS(text: string | null | undefined, onAndroid = false): void {
  useEffect(() => {
    if ((Platform.OS === "ios" || onAndroid) && text) AccessibilityInfo.announceForAccessibilityWithOptions(text, { queue: true });
  }, [text, onAndroid]);
}

/**
 * An error in a line of its own, said once when it comes and once for each change. It is there also without an error, so
 * that one hidden for a while (`hidden`) isn't said again when it is back. Said by request on both phones, not a live
 * region: TalkBack stays silent about a live view that has just been added.
 */
export function ErrorLine({
  error,
  hidden,
  ...props
}: Omit<ComponentProps<typeof Text>, "children"> & { error: string | null | undefined; hidden?: boolean }) {
  const said = useRef("");
  useEffect(() => {
    if (error && (hidden || said.current === error)) return;
    said.current = error ?? "";
    if (error) AccessibilityInfo.announceForAccessibilityWithOptions(error, { queue: true });
  }, [error, hidden]);
  return error && !hidden ? <Text {...props}>{error}</Text> : null;
}

/** A line of text a screen reader says when it appears or changes, but not while it is quiet. */
export function LiveText({ quiet, ...props }: ComponentProps<typeof Text> & { quiet?: boolean }) {
  useSpokenOnIOS(quiet ? "" : (props.accessibilityLabel ?? words(props.children)));
  return <Text {...props} accessibilityLiveRegion={quiet ? "none" : "polite"} />;
}
