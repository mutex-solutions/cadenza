import { S } from "@cadenza/strings";

const words = S.notifications;

/**
 * What is wrong with one source's notifications, each with one remedy.
 * disconnected: they are on, but the server doesn't have this phone. away: the server can't be reached now. relay: this
 * phone can't register, as the relay doesn't answer. nopush: the server can't send to phones. unsaved: a change didn't
 * reach the server.
 */
export type Trouble = "disconnected" | "away" | "relay" | "nopush" | "unsaved";

/** What stands under a source, with the word of its one remedy; undefined when only its owner can help. */
export const TROUBLE: Record<Trouble, { words: string; fix?: string }> = {
  disconnected: { words: words.disconnected, fix: words.reconnect },
  away: { words: words.disconnected, fix: words.retry },
  relay: { words: words.relayUnreachable, fix: words.retry },
  nopush: { words: words.pushNotSetUp },
  unsaved: { words: words.failed, fix: words.retry },
};
