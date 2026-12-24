import { injectStyles } from "./styles.ts";

/** A table's scroll box gets a Tab stop only when there is more to read. */
export function watchTableScroll(box: HTMLElement, label: string): () => void {
  box.setAttribute("role", "region");
  box.setAttribute("aria-label", label.trim() || "Table");
  box.tabIndex = 0;
  // Both the column and its contents can resize (for example after fonts load).
  const observer =
    typeof ResizeObserver === "function" &&
    new ResizeObserver(() => {
      box.tabIndex = box.scrollWidth > box.clientWidth ? 0 : -1;
    });
  const table = box.firstElementChild;
  if (observer && table) {
    observer.observe(box);
    observer.observe(table);
  }
  return () => {
    if (observer) observer.disconnect();
  };
}

/** Wrap rendered Markdown tables without changing the table or any of its controls. */
export function prepareMarkdownTables(root: HTMLElement, label: string): (() => void) | undefined {
  const tables = root.querySelectorAll("table:not(.cz-table)");
  if (!tables.length) return;
  const doc = root.ownerDocument;
  injectStyles(doc);
  const cleanups = Array.from(tables, (table) => {
    let box = table.parentElement;
    if (!box?.classList.contains("cz-md-scroll")) {
      box = doc.createElement("div");
      box.className = "cz-md-scroll";
      table.before(box);
      box.append(table);
    }
    return watchTableScroll(box, label);
  });
  return () => cleanups.forEach((cleanup) => cleanup());
}
