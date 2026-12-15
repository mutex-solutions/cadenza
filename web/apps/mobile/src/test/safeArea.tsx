import type { ReactNode } from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";

const METRICS = { frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 0, left: 0, right: 0, bottom: 0 } };

/** A render wrapper with fixed safe-area insets, for components that read them (Sheet, Toast). */
export function SafeArea(props: { children: ReactNode }) {
  return <SafeAreaProvider initialMetrics={METRICS}>{props.children}</SafeAreaProvider>;
}
