/**
 * Choosing your @name, on the screen after sign-up and in the Change dialog of Settings. Nothing is asked while you
 * type. The screen after sign-up never holds you up: whatever the server answers, you are signed in and can go on.
 */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { keptName, knowsNames, letterProblem, nameRefusal, NO_REFUSAL, startName, typedName, type NameRefusal } from "./names.ts";

export interface NameChoiceState extends NameRefusal {
  readonly typed: string;
  /** What to say when it couldn't be saved though the name may be fine: no connection, or a server in trouble. */
  readonly unsaved: string;
  /** Nobody knows whether it was saved: the answer was lost, and the server can't be asked. */
  readonly unsure: boolean;
  readonly busy: boolean;
  /** Nothing is left to choose: go on. */
  readonly done: boolean;
}

/** Whether the server said no, rather than nothing or that it is in trouble. */
const answered = (e: unknown) => e instanceof ApiError && e.status >= 400 && e.status < 500;

export class NameChoice {
  private state: NameChoiceState;
  private readonly listeners = new Set<() => void>();
  private readonly settings: boolean;

  /** `start` is what the field of the Change dialog begins with; without it this is the screen after sign-up. */
  constructor(
    private readonly client: Pick<Client, "call">,
    private people: PeopleSettings,
    start?: string,
  ) {
    this.settings = start !== undefined;
    this.state = { ...NO_REFUSAL, typed: start ?? startName(people), unsaved: "", unsure: false, busy: false, done: false };
  }

  getState = (): NameChoiceState => this.state;

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private set(change: Partial<NameChoiceState>): void {
    this.state = { ...this.state, ...change };
    for (const fn of this.listeners) fn();
  }

  type(text: string): void {
    this.set({ ...NO_REFUSAL, typed: text, unsaved: "", unsure: false });
  }

  /** A press on one of the offered names. */
  pick(name: string): void {
    this.type(name);
  }

  /** Makes the typed name yours. The settings as they are then, or undefined when it didn't happen: the state says why. */
  async save(): Promise<PeopleSettings | undefined> {
    if (this.state.busy) return undefined;
    const name = typedName(this.state.typed);
    // Nothing typed after sign-up is Not now.
    if (!name && !this.settings) return void this.set({ done: true });
    const wrong = letterProblem(this.state.typed);
    if (wrong) return void this.set(wrong);
    this.set({ ...NO_REFUSAL, unsaved: "", unsure: false, busy: true });
    // Another tab or device may have chosen one since: a first choice leaves that one as it is.
    const first = !this.people.handle && knowsNames(this.people);
    try {
      return this.saved(await this.client.call("people-set", { body: { handle: name, ...(first && { handle_first: true }) } }), name);
    } catch (e) {
      if (answered(e)) return void this.set({ busy: false, ...this.failed(e, name) });
      // It may have been saved all the same: the server knows.
      const now = await this.client.call("people").catch(() => undefined);
      if (now && (first ? now.handle : now.handle === name)) return this.saved(now, name);
      this.set({ busy: false, ...(now ? this.failed(e, name) : { unsure: true, unsaved: this.lost(e) }) });
      return undefined;
    }
  }

  private saved(now: PeopleSettings, name: string): PeopleSettings {
    this.people = now;
    // The screen after sign-up has nothing left to ask, whichever name it is. In Settings, changing it is another question.
    const other = this.settings && now.handle !== name;
    this.set({ busy: false, done: !other, error: other ? `You're @${now.handle} here now. You chose it in another tab or app.` : "" });
    return now;
  }

  private failed(e: unknown, name: string): Partial<NameChoiceState> {
    const refused = nameRefusal(e, name);
    if (refused) return refused;
    if (this.settings) return { unsaved: e instanceof ApiError && e.offline ? "The server didn't respond. Try again." : errorLine(e) };
    const kept = keptName(this.people);
    return {
      unsaved: `You can continue. ${kept && `@${kept} stays reserved for you, and you can change it in Settings → People.`}`.trim(),
    };
  }

  private lost(e: unknown): string {
    if (this.settings) return errorLine(e);
    return "The server didn't respond, so your @name may not be saved. You can continue and check it in Settings → People.";
  }
}
