/**
 * Results a screen reader says by itself, one way on each phone: Android speaks a live region, iOS has none and is
 * asked to say the words.
 */
import { Children, useEffect, type ComponentProps, type ReactNode } from "react";
import { AccessibilityInfo, Platform } from "react-native";
import { Text } from "./Text";

const words = (children: ReactNode): string =>
  Children.toArray(children)
    .filter((c) => typeof c === "string" || typeof c === "number")
    .join("");

/** Says new words with VoiceOver. For a box with accessibilityLiveRegion; a line of text is a LiveText. */
export function useSpokenOnIOS(text: string | null | undefined): void {
  useEffect(() => {
    if (Platform.OS === "ios" && text) AccessibilityInfo.announceForAccessibilityWithOptions(text, { queue: true });
  }, [text]);
}

/** A line of text a screen reader says when it appears or changes, but not while it is quiet. */
export function LiveText({ quiet, ...props }: ComponentProps<typeof Text> & { quiet?: boolean }) {
  useSpokenOnIOS(quiet ? "" : (props.accessibilityLabel ?? words(props.children)));
  return <Text {...props} accessibilityLiveRegion={quiet ? "none" : "polite"} />;
}
