/** The + menu loads just after the library shows (bundle budget); until then a plain + holds its place. */
import { Suspense } from "react";
import { lazy } from "../../app/lazy.ts";

const Menu = lazy(() => import("./AddMenu.tsx").then((m) => ({ default: m.AddMenu })));

export function LazyAddMenu() {
  return (
    <Suspense
      fallback={
        <div className="cz-menu-wrap">
          <button type="button" className="cz-icon-btn" aria-label="Add a canvas or files" disabled>
            +
          </button>
        </div>
      }
    >
      <Menu />
    </Suspense>
  );
}
