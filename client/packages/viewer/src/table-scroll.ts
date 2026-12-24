// Model a table's keyboard scroll box from both the available width and the size of its contents.
import { injectStyles } from "./styles.ts";

/** A table's scroll box gets a Tab stop only when there is more to read. */
export function watchTableScroll(box: HTMLElement, label: string): () => void {
  const setOverflow = (overflows: boolean) => {
    // Removing the Tab stop must not blur a reader who is already inside it.
    box.tabIndex = overflows ? 0 : -1;
    if (overflows) {
      box.setAttribute("role", "group");
      box.setAttribute("aria-label", label.trim() || "Table 1");
    } else {
      box.removeAttribute("role");
      box.removeAttribute("aria-label");
    }
  };
  const table = box.firstElementChild;
  if (typeof ResizeObserver !== "function" || !table) {
    setOverflow(true);
    return () => undefined;
  }
  const observer = new ResizeObserver(() => setOverflow(box.scrollWidth > box.clientWidth));
  observer.observe(box);
  observer.observe(table);
  return () => observer.disconnect();
}

/** Wrap rendered Markdown tables without changing the table or any of its controls. */
export function prepareMarkdownTables(root: HTMLElement, label = ""): (() => void) | undefined {
  const tables = root.querySelectorAll<HTMLTableElement>("table:not(.cz-table)");
  if (!tables.length) return;
  const doc = root.ownerDocument;
  injectStyles(doc);
  const cleanups = Array.from(tables, (table, i) => {
    let box = table.parentElement;
    if (!box?.classList.contains("cz-md-scroll")) {
      box = doc.createElement("div");
      box.className = "cz-md-scroll";
      table.before(box);
      box.append(table);
    }
    const numbered = label.trim() ? `${label.trim()}, table ${i + 1}` : `Table ${i + 1}`;
    return watchTableScroll(box, table.caption?.textContent?.trim() || table.title.trim() || numbered);
  });
  return () => cleanups.forEach((cleanup) => cleanup());
}
