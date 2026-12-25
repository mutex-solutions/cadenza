import { useEffect, useRef, type ComponentRef } from "react";
import type { TextInput } from "react-native";
import { moveReader } from "./useTitleFocus";

/**
 * Puts a screen reader on the field a button just opened. When the button goes away with it, TalkBack falls back to the
 * top of the screen and nothing says that there is something to fill in.
 */
export function useFieldFocus(opened: boolean) {
  const ref = useRef<ComponentRef<typeof TextInput>>(null);
  useEffect(() => {
    if (opened) moveReader(() => ref.current);
  }, [opened]);
  return ref;
}
