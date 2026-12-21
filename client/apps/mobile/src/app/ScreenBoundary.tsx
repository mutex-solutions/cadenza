import { Component, type ReactNode } from "react";
import { ScreenProblem } from "./ScreenProblem";

/** Shows a message and Try again instead of an empty screen when a screen fails to draw. */
export class ScreenBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };

  static getDerivedStateFromError(): { failed: boolean } {
    return { failed: true };
  }

  override componentDidCatch(error: unknown): void {
    console.warn("A screen failed to draw", error);
  }

  override render(): ReactNode {
    if (!this.state.failed) return this.props.children;
    return <ScreenProblem onRetry={() => this.setState({ failed: false })} />;
  }
}
