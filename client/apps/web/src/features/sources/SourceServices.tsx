import { useMemo, type ReactNode } from "react";
import { uploadFiles } from "@cadenza/app-transport";
import { fileResolver, toUploadItems } from "../../app/files.ts";
import { PathBase } from "../../app/router.tsx";
import { ServicesProvider, useServices, type Services } from "../../app/services.tsx";
import type { SourceScope } from "./sourceModel.ts";

/** The address prefix of a source's screens. */
function sourceBase(id: string): string {
  return `/sources/${encodeURIComponent(id)}`;
}

/**
 * Gives everything inside it a source's services in place of the home
 * server's: its client and token, library and live updates. Rows, the
 * artifact page and its menus then talk to that source only.
 */
export function SourceServices({ scope, children }: { scope: SourceScope; children: ReactNode }) {
  const home = useServices();
  const services = useMemo<Services>(
    () => ({
      ...home,
      home,
      client: scope.client,
      source: scope.source,
      sync: scope.sync,
      library: scope.library,
      resolveFile: fileResolver(scope.client),
      upload: async (files) => (files.length ? uploadFiles(scope.client, await toUploadItems(files, home.converter)) : []),
      onChange: () => () => undefined,
      unauthorized: { handler: () => {} },
    }),
    [home, scope],
  );
  return (
    <ServicesProvider value={services}>
      <PathBase.Provider value={sourceBase(scope.source.id)}>{children}</PathBase.Provider>
    </ServicesProvider>
  );
}
