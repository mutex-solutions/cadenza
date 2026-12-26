/** Whether something new came into a live line while `f` ran: a screen reader stays silent about words that just stay. */
export async function speaks(line: Element, f: () => unknown): Promise<boolean> {
  let news = false;
  const heard = (all: MutationRecord[]) => {
    news ||= all.some((r) => r.type === "characterData" || r.addedNodes.length > 0);
  };
  const ears = new MutationObserver(heard);
  ears.observe(line, { childList: true, characterData: true, subtree: true });
  await f();
  heard(ears.takeRecords());
  ears.disconnect();
  return news;
}
