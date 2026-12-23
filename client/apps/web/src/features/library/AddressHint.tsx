/** What the search offers for a pasted address; it loads when the text could be one (bundle budget). */
import { lazy, Suspense } from "react";

const SearchAddress = lazy(() => import("../links/SearchAddress.tsx"));

export function AddressHint({ q }: { q: string }) {
  return /[.:]/.test(q) ? (
    <Suspense fallback={null}>
      <SearchAddress q={q} />
    </Suspense>
  ) : null;
}
