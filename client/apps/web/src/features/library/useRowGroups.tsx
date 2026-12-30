// A search flattens the sections, and a star changes groups. React keys alone only work within one parent.
import { useLayoutEffect, useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { openRowMenu } from "./rowEl.ts";

/** Render the portals as siblings. Each group places their list items in reading order without replacing the links. */
export function useRowGroups(currentId: string | undefined, row: (item: LibraryItem, said?: string) => ReactNode) {
  const previous = useRef(new Map<string, HTMLLIElement>());
  const hosts = new Map<string, HTMLLIElement>();
  const links: ReactNode[] = [];
  useLayoutEffect(() => {
    previous.current = hosts;
  });

  function group(items: LibraryItem[], said?: string) {
    if (!items.length) return null;
    const children = items.map((it) => {
      let li = previous.current.get(it.id);
      if (!li) {
        li = document.createElement("li");
        li.className = "lrow";
        li.oncontextmenu = openRowMenu;
      }
      hosts.set(it.id, li);
      links.push(createPortal(row(it, said), li, it.id));
      return li;
    });
    // React owns the ul and each portal's contents. Move only the list items that changed position.
    return (
      <ul
        className="group"
        ref={(ul) => {
          if (!ul) return;
          // Removing an earlier result must not move (and blur) the focused link after it.
          const keep = new Set<Element>(children);
          for (const li of [...ul.children]) if (!keep.has(li)) li.remove();
          children.forEach((li, i) => {
            li.toggleAttribute("data-current", items[i]?.id === currentId);
            if (ul.children[i] !== li) ul.insertBefore(li, ul.children[i] ?? null);
          });
        }}
      />
    );
  }
  return { group, links };
}
