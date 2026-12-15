/** How a card reports back to the artifact page after an action. */
export interface Notify {
  /** Shows the message, with Undo when undo is given; then reloads. */
  done: (text: string, undo?: () => Promise<void>) => void;
  /** Reloads the artifact and its access state. */
  changed: () => void;
}
