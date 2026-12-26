/** Test data about your own @name. */
import { own } from "@cadenza/app-state/test/names";

/** The settings of a server before v0.3.8, or a Local one. */
export const oldOwn = (handle = "") => own({ handle, people_field: undefined, suggested: undefined, suggested_from: undefined });

export const notFree = (name: string, ...free: string[]) => ({
  status: 409,
  body: { error: { kind: "conflict", message: `@${name} is not free here`, fix: "pick another one", reason: "handle_not_free", free } },
});
