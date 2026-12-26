/** A server's answers about your @name, for the tests of the stores. */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";

export function own(x: Partial<PeopleSettings> = {}): PeopleSettings {
  return {
    handle: "",
    name: "Mai Tran",
    email: "mai.tran@gmail.com",
    who_can_send: "approve",
    contacts: [],
    blocked: [],
    sent_to: [],
    people_field: "everybody",
    suggested: "mai.tran",
    suggested_from: "email",
    ...x,
  };
}

export const notFree = (...free: string[]) =>
  new ApiError("conflict", "@mai is not free here", 409, "pick another one", undefined, { reason: "handle_not_free", free });
export const changed = (now: string) =>
  new ApiError("conflict", "you are not @mai here any more", 409, "look at your @name and try again", undefined, {
    reason: "handle_changed",
    free: [now],
  });
export const tooSoon = () =>
  new ApiError("conflict", "you changed your @name less than 30 days ago", 409, "you can change it again on 25 January", undefined, {
    reason: "handle_too_soon",
  });
export const offline = () => new ApiError("offline", "no answer", 0);

type Answers = Record<string, (o: { body?: unknown; query?: unknown; params?: unknown }) => unknown>;

/** A client that answers by endpoint name and records every call. */
export function fakeClient(answers: Answers) {
  const calls: { name: string; body?: unknown; query?: unknown; params?: unknown }[] = [];
  const call = async (name: string, o: Record<string, unknown> = {}) => {
    calls.push({ name, ...o });
    const answer = answers[name];
    if (!answer) throw new ApiError("not_found", `no ${name}`, 404);
    return answer(o);
  };
  return { client: { call } as unknown as Pick<Client, "call">, calls };
}
