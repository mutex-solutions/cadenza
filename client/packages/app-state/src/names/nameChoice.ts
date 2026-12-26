/**
 * Choosing your @name, on the screen after sign-up and in the Change dialog of Settings. Nothing is asked while you
 * type. The screen after sign-up never holds you up: whatever the server answers, you are signed in and can go on.
 */
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { keptName, letterProblem, nameRefusal, NO_REFUSAL, startName, typedName, type NameRefusal } from "./names.ts";

export interface NameChoiceState extends NameRefusal {
  readonly typed: string;
  /** What to say when it couldn't be saved though the name may be fine: no connection, or a server in trouble. */
  readonly unsaved: string;
  readonly busy: boolean;
  /** Nothing is left to choose: go on. */
  readonly done: boolean;
}

export class NameChoice {
  private state: NameChoiceState;
  private readonly listeners = new Set<() => void>();
  private readonly settings: boolean;

  /** `start` is what the field of the Change dialog begins with; without it this is the screen after sign-up. */
  constructor(
    private readonly client: Pick<Client, "call">,
    private readonly people: PeopleSettings,
    start?: string,
  ) {
    this.settings = start !== undefined;
    this.state = { ...NO_REFUSAL, typed: start ?? startName(people), unsaved: "", busy: false, done: false };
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
    this.set({ ...NO_REFUSAL, typed: text, unsaved: "" });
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
    this.set({ ...NO_REFUSAL, unsaved: "", busy: true });
    try {
      const now = await this.client.call("people-set", { body: { handle: name } });
      this.set({ busy: false, done: true });
      return now;
    } catch (e) {
      this.set({ busy: false, ...this.failed(e, name) });
      return undefined;
    }
  }

  private failed(e: unknown, name: string): Partial<NameChoiceState> {
    // Another tab or device chose one meanwhile: this screen has nothing left to ask.
    if (!this.settings && e instanceof ApiError && e.reason === "handle_too_soon") return { done: true };
    const refused = nameRefusal(e, name);
    if (refused) return refused;
    if (this.settings) return { unsaved: errorLine(e) };
    const kept = keptName(this.people);
    return { unsaved: `You can go on. ${kept && `@${kept} stays kept for you, and you can change it in Settings → People.`}`.trim() };
  }
}
