// The core's side of pages: it decides whether an attachment shows as pages, loads the code for them only then, and
// passes the host's calls on. Until that code is there, and if it never comes, the parts show as one list.
import { pageOfPart, pagesOf } from "@cadenza/app-state";
import { h } from "./dom.ts";
import { loadPages } from "./lazy.ts";
import type { Ctx, PageButton, PagedView, PagePlace, PostViewer, View } from "./types.ts";

/** A paged attachment whose pages may still be loading. */
export class PagedSection {
  private view: PagedView | null = null;
  private gone = false;
  private counts: Record<string, number> = {};
  /** A place asked for before the pages were there. */
  private wanted: PagePlace | undefined;

  constructor(
    ctx: Ctx,
    private readonly section: HTMLElement,
    private readonly data: View,
  ) {
    const host = ctx.opts.pages ?? {};
    const note = h(ctx.doc, "p", { class: "cz-loading", text: "Loading…", attrs: { lang: "en", role: "status" } });
    section.classList.add("cz-paging");
    section.prepend(note);
    const done = () => {
      note.remove();
      section.classList.remove("cz-paging");
    };
    loadPages().then((m) => {
      if (this.gone) return;
      try {
        this.view = m.openPages({ doc: ctx.doc, section, view: data, host: { ...host, at: this.wanted ?? host.at } });
        this.view.countQuestions(this.counts);
      } catch {
        // The list stays.
      }
      done();
    }, done);
    ctx.cleanups.push(() => {
      this.gone = true;
      this.view?.destroy();
    });
  }

  countQuestions(counts: Record<string, number>): void {
    this.counts = counts;
    this.view?.countQuestions(counts);
  }

  /** Whether this attachment draws `part`. */
  has(part: string | undefined): boolean {
    return !!part && !!this.section.querySelector(`.cz-slot[data-slot="${part.replace(/["\\]/g, "\\$&")}"]`);
  }

  open(place: PagePlace, how?: "push" | "replace"): boolean {
    if (!pagesOf(this.data).some((p) => p.id === place.page)) {
      if (this.view) this.view.missing();
      else this.wanted ??= place;
      return false;
    }
    if (this.view) return this.view.open(place, how);
    this.wanted = place;
    return true;
  }

  back(): boolean {
    return this.view?.back() ?? false;
  }

  press(what: PageButton): void {
    this.view?.press(what);
  }

  /** Opens the page `part` is on, with the part in view. */
  reveal(part: string, how?: "push" | "replace"): boolean {
    const page = pageOfPart(pagesOf(this.data), part);
    return !!page && this.open({ page: page.id, part }, how);
  }
}

/** Whether an attachment shows as pages: it has a page map, and the host can show pages. */
export function isPaged(ctx: Ctx, view: View): boolean {
  return !!ctx.opts.pages && pagesOf(view).length > 0;
}

/** The page calls of a post's viewer, over its paged attachments. */
export function pageMoves(
  paged: PagedSection[],
  sections: HTMLElement[],
  show: (i: number) => void,
): Pick<PostViewer, "openPage" | "pageBack" | "pressPage" | "showSpot"> {
  return {
    openPage: (place, how) => paged.some((p) => p.open(place, how)),
    pageBack: () => paged.some((p) => p.back()),
    pressPage: (what) => paged[0]?.press(what),
    showSpot(spot, how) {
      const at = sections.findIndex((x) => Number(x.dataset.index) === spot.attachment);
      const { page } = spot;
      if (page && paged.some((p) => p.open({ page }, how))) return;
      const pages = paged.find((p) => p.has(spot.block));
      if (!(spot.block && pages?.reveal(spot.block, how)) && at >= 0) show(at);
    },
  };
}
