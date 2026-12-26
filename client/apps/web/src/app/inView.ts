/** Brings a field and what belongs to it into view, the least important first: the last one wins where not all fit. */
export function inView(...parts: (Element | null | undefined)[]): void {
  for (const part of parts) part?.scrollIntoView?.({ block: "nearest" });
}

/** The button that sends the form a field is in. It stands below what the field opens and says. */
export const sendButton = (field: Element | null): Element | null => field?.closest("form")?.querySelector("[type=submit]") ?? null;
