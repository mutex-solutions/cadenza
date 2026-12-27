// How long a note waits between edits, checks and retries.
/**
 * How long typing pauses before the note is written and sent.
 * @internal Exported for its tests.
 */
export const NOTE_PAUSE_MS = 800;

/**
 * How long a phone-only note stays unchanged before its text is kept as a version to go back to.
 * @internal Exported for its tests.
 */
export const NOTE_IDLE_MS = 5 * 60_000;

/**
 * When a note whose news could not be read is read again.
 * @internal Exported for its tests.
 */
export const LOOK_AGAIN_MS = 30_000;

/** When an editor that didn't take a text from elsewhere is asked again. */
export const SHOW_AGAIN_MS = 5_000;

/** How long leaving a note waits for the phone or the source to take the last words, before the person is asked. */
export const SAFE_WAIT_MS = 2_000;
