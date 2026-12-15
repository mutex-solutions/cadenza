import type { Crumb } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { Menu, type MenuItem } from "./ui/Menu.tsx";

/**
 * The header over an artifact: where it is (`vm0 › shop-web › title`, plan
 * §5.2) and its ⋯ menu, in the shell's page header (so with the sidebar
 * hidden it starts with the sidebar icon and "Library ›"). The repo shows
 * only that session's work in the library.
 */
export function ArtifactHeader({ crumbs, menu }: { crumbs: Crumb[]; menu: MenuItem[] }) {
  const { library } = useServices();
  const path = crumbs.map(({ label, session }) => ({
    label,
    onClick: session ? () => library.setFilters((f) => ({ ...f, session })) : undefined,
  }));
  return <PageHeader crumbs={path} actions={<Menu label="More" items={menu} />} />;
}
