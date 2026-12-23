// Half-written answers and comments, one per question or version, kept in the tab they were written in until sent.
const PREFIX = "cadenza.answer.";

/** The words kept under this key; empty when there are none. */
export function readAnswer(key: string): Record<string, string> {
  try {
    const raw: unknown = JSON.parse(sessionStorage.getItem(PREFIX + key) ?? "null");
    return Object.fromEntries(Object.entries(raw ?? {}).filter((e): e is [string, string] => typeof e[1] === "string"));
  } catch {
    return {};
  }
}

/** Keeps the words under this key; with none left the key goes. */
export function keepAnswer(key: string, answer: Record<string, string | null | undefined>): void {
  try {
    if (!Object.values(answer).some(Boolean)) sessionStorage.removeItem(PREFIX + key);
    else sessionStorage.setItem(PREFIX + key, JSON.stringify(answer));
  } catch {
    /* storage blocked: nothing is kept */
  }
}

export function forgetAnswers(): void {
  try {
    for (const k of Object.keys(sessionStorage)) if (k.startsWith(PREFIX)) sessionStorage.removeItem(k);
  } catch {
    /* storage blocked: nothing is kept */
  }
}
