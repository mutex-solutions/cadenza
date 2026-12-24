/** The library's ⋯ menu loads just after the library shows (bundle budget); a plain ⋯ holds its place. */
import { Suspense } from "react";
import { lazy } from "../../app/lazy.ts";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";

const Menu = lazy(() => import("./LibraryMenu.tsx").then((m) => ({ default: m.LibraryMenu })));

export function LazyLibraryMenu() {
  return (
    <Suspense
      fallback={
        <button type="button" className="ibtn" aria-label={S.library.more} disabled>
          <Icon name="more" size={18} />
        </button>
      }
    >
      <Menu />
    </Suspense>
  );
}
