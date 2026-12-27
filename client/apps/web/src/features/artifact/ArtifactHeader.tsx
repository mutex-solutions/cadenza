import type { ReactNode } from "react";
import type { Crumb } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { navigate } from "../../app/router.tsx";
import { BackBar } from "../../app/shell/BackBar.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { useNarrow } from "../../app/useNarrow.ts";
import { Menu, type MenuItem } from "./ui/Menu.tsx";

/** The header over an artifact: its path, the width button and ⋯ menu; a session or source in the path filters the library. */
export function ArtifactHeader({ crumbs, menu, width, edit }: { edit?: () => void; crumbs: Crumb[]; menu: MenuItem[]; width: ReactNode }) {
  const { library, sources } = useServices();
  const path = crumbs.map(({ label, session, source }) => ({
    label,
    onClick: session
      ? () => library.setFilters((f) => ({ ...f, session }))
      : source
        ? () => {
            sources.setOnly(source);
            navigate("/");
          }
        : undefined,
  }));
  const narrow = useNarrow();
  const more = (
    <>
      {edit && (
        <button type="button" className="cz-btn primary" onClick={edit}>
          Edit
        </button>
      )}
      <Menu label="More" items={menu} />
    </>
  );
  // On a phone the path moves above the title, and the artifact already has the whole screen.
  if (narrow) return <BackBar actions={more} />;
  return (
    <PageHeader
      crumbs={path}
      actions={
        <>
          {width}
          {more}
        </>
      }
    />
  );
}
