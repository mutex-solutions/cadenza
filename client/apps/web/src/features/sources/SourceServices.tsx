import { useMemo, type ReactNode } from "react";
import { uploadFiles } from "@cadenza/app-transport";
import { fileResolver, toUploadItems } from "../../app/files.ts";
import { PathBase } from "../../app/router.tsx";
import { ServicesProvider, useServices, type Services } from "../../app/services.tsx";
import type { SourceScope } from "./sourceModel.ts";

function sourceBase(id: string): string {
  return `/sources/${encodeURIComponent(id)}`;
}

/** Gives everything inside it a source's services (client, library, live updates) in place of the home server's. */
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
      onChange: (f) => scope.sync.onChange((e) => e && f(e)),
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
