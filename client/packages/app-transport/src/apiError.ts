// How a call to a server fails.
import type { NotificationSettings } from "./api.gen.ts";

/** An id as the server makes them (internal/kernel/id.go), bare or in quotes: a short prefix, then 26 or, before v0.2, 16 characters. */
const ID = /(^|\s)("?)[a-z]{1,5}_(?:[a-z2-7]{26}|[a-z2-7]{16})\2(?=[\s;:,)]|\.?$|\.\s)/g;
/** What an id after it stands for something on its own, not for the name of the word before. */
const ALONE = /(?:^|[;:,]|\b(?:of|is|in|on|for|to|by|from|with|and|or))$/;

/** A message without its ids: they are for agents, who name things by them, and mean nothing to a person. */
function withoutIds(message: string): string {
  return message.replace(ID, (_, gap: string, _quote: string, at: number, all: string) =>
    ALONE.test(all.slice(0, at)) ? `${gap}this` : "",
  );
}

/**
 * An error in our own words, for the person to read: what couldn't be done, and what to do. Only these and the server's
 * are shown as they are (errorLine); of any other error, the phone's or the browser's, people read a plain sentence.
 */
export class PlainError extends Error {}

/** Does work of the phone or the browser; when that fails, the error says so in these words and keeps theirs as its cause. */
export async function orSay<T>(words: string, work: () => T | Promise<T>): Promise<T> {
  try {
    return await work();
  } catch (e) {
    throw e instanceof PlainError ? e : new PlainError(words, { cause: e });
  }
}

/** An error from the server ({error: {kind, message, fix}}) or from the network. */
export class ApiError extends PlainError {
  readonly kind: string;
  readonly fix: string | undefined;
  /** HTTP status; 0 when the server could not be reached, also when a proxy says so. */
  readonly status: number;
  /** Existing artifact a conflict is about, when the server names one. */
  readonly artifactId: string | undefined;
  /** Seconds to wait before trying again, after a rate limit (429). */
  readonly retryAfter: number | undefined;
  /** Which refusal of its kind this is, when the apps do something about it, e.g. "handle_not_free". */
  readonly reason: string | undefined;
  /** @names that are free, when the one asked for is not. */
  readonly free: readonly string[];
  /** The notification settings as they are, when a choice made on older ones was refused. */
  readonly notifications: NotificationSettings | undefined;
  /** A "not signed in" to a request from before the sign-in there is now: it says nothing about that one. */
  earlier = false;
  /** Nothing left the device: there was no way to the server when it was asked for. */
  readonly neverSent: boolean;

  constructor(
    kind: string,
    message: string,
    status: number,
    fix?: string,
    artifactId?: string,
    more: {
      retryAfter?: number;
      reason?: string;
      free?: readonly string[];
      notifications?: NotificationSettings;
      neverSent?: boolean;
    } = {},
  ) {
    super(withoutIds(message));
    this.name = "ApiError";
    this.kind = kind;
    this.status = status;
    this.fix = fix;
    this.artifactId = artifactId;
    this.retryAfter = more.retryAfter;
    this.reason = more.reason;
    this.free = more.free ?? [];
    this.notifications = more.notifications;
    this.neverSent = more.neverSent ?? false;
  }

  /** True when too many tries were made for now; retryAfter says how long to wait. */
  get rateLimited(): boolean {
    return this.status === 429 || this.kind === "rate_limited";
  }

  /** True when the caller is not logged in, or the login has expired. */
  get unauthorized(): boolean {
    return this.status === 401 || this.kind === "unauthorized";
  }

  get offline(): boolean {
    return this.status === 0;
  }
}

/** The error of a change whose answer never came: the server may have made it. */
export const unanswered = () =>
  new ApiError("offline", "The server didn't respond, so this may have gone through. Check before you try again.", 0);

/** The error of a call that got no answer: the connection failed, or took too long. */
export const unreachable = () => new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0);

const KEPT = "Your words are kept here.";

/** The error of a change that never left the device. words: it carries something you wrote, which stays in its form. */
export const notSent = (words: boolean) =>
  new ApiError("offline", "No connection to the server. Nothing was sent.", 0, words ? KEPT : undefined, undefined, { neverSent: true });

/** Why words didn't go when their files couldn't: whatever became of the files, the words never left. */
export function heldBack(e: unknown): unknown {
  if (!(e instanceof ApiError) || !e.offline) return e;
  return new ApiError(e.kind, e.message, 0, e.neverSent ? KEPT : `Nothing was sent. ${KEPT}`, undefined, { neverSent: true });
}
