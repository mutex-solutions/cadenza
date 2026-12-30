/** How a card reports back to the artifact page after an action. */
export interface Notify {
  /** The question is open for writing before the take-back finishes. */
  reopening?: { question: string; reply: string; wait: Promise<unknown>; failed?: boolean };
  reopen?: (question: string, reply: string, wait: Promise<unknown>) => void;
  /** Shows the message, with Undo when undo is given, for ms when that is not the usual time; then reloads. */
  done: (text: string, undo?: () => Promise<void>, ms?: number, answer?: { reply: string; review?: boolean }) => void;
  /** Reloads the artifact and its access state. */
  changed: () => void;
}
