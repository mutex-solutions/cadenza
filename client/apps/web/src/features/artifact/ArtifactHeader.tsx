import type { Crumb } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { useNarrow } from "../../app/useNarrow.ts";
import { Menu, type MenuItem } from "./ui/Menu.tsx";

/** The header over an artifact: its path and ⋯ menu; clicking the session in the path filters the library. */
export function ArtifactHeader({ crumbs, menu }: { crumbs: Crumb[]; menu: MenuItem[] }) {
  const { library } = useServices();
  const path = crumbs.map(({ label, session }) => ({
    label,
    onClick: session ? () => library.setFilters((f) => ({ ...f, session })) : undefined,
  }));
  const narrow = useNarrow();
  const more = <Menu label="More" items={menu} />;
  // On a phone the path moves above the title.
  if (narrow) return <BackBar actions={more} />;
  return <PageHeader crumbs={path} actions={more} />;
}
