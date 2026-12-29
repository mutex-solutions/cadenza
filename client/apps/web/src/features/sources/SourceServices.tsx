import { useMemo, type ReactNode } from "react";
import { ownFileLink } from "@cadenza/app-state";
import { fileResolver } from "../../app/files.ts";
import { PathBase } from "../../app/router.tsx";
import { ServicesProvider, useServices, type Services } from "../../app/services.tsx";
import { sawFile } from "./pictures.ts";
import type { SourceScope } from "./sourceModel.ts";

function sourceBase(id: string): string {
  return `/sources/${encodeURIComponent(id)}`;
}

/** Gives everything inside it a source's services (client, library, live updates) in place of the home server's. */
export function SourceServices({ scope, children }: { scope: SourceScope; children: ReactNode }) {
  const home = useServices();
  const services = useMemo<Services>(() => {
    const resolve = fileResolver(scope.client);
    return {
      ...home,
      home,
      client: scope.client,
      source: scope.source,
      sync: scope.sync,
      library: scope.library,
      resolveFile: async (sha256, name, of) => {
        const link = await ownFileLink(scope.client, await resolve(sha256, name, of));
        sawFile(scope.source.url, link);
        return link;
      },
      upload: (files) => home.uploadTo(scope.client, files),
      onChange: (f) => scope.sync.onChange(f),
      unauthorized: { handler: () => {} },
    };
  }, [home, scope]);
  return (
    <ServicesProvider value={services}>
      <PathBase.Provider value={sourceBase(scope.source.id)}>{children}</PathBase.Provider>
    </ServicesProvider>
  );
}
