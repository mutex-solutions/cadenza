import { Component, type ReactNode } from "react";
import { ScreenProblem } from "./ScreenProblem";

interface Props {
  /** The screen inside; another one is drawn afresh after one failed. */
  at?: object;
  /** Leaves the screen; without it there is nowhere to go back to. */
  onBack?: () => void;
  /** Gets what the screen shows anew, before Try again draws it. */
  reload?: () => Promise<unknown> | undefined;
  children: ReactNode;
}

interface State {
  failed: boolean;
  /** Try again was pressed and is still loading. */
  trying?: boolean;
  at?: object;
}

/** Shows a message, Back and Try again instead of an empty screen when a screen fails to draw. */
export class ScreenBoundary extends Component<Props, State> {
  override state: State = { failed: false, at: this.props.at };

  static getDerivedStateFromError(): Partial<State> {
    return { failed: true };
  }

  static getDerivedStateFromProps(props: Props, state: State): State | null {
    return props.at === state.at ? null : { failed: false, trying: false, at: props.at };
  }

  override componentDidCatch(error: unknown): void {
    console.warn("A screen failed to draw", error);
  }

  private readonly retry = async (): Promise<void> => {
    const { at, reload } = this.props;
    this.setState({ trying: true });
    // Out of reach: what is saved is drawn once more.
    await reload?.()?.catch(() => undefined);
    // Another screen may show by now.
    this.setState((now) => (now.at === at ? { failed: false, trying: false } : null));
  };

  override render(): ReactNode {
    if (!this.state.failed) return this.props.children;
    return <ScreenProblem onBack={this.props.onBack} onRetry={() => void this.retry()} trying={this.state.trying} />;
  }
}
