// The editor on a new drawing that the server never got.
import { navigate, PathBase } from "../../../app/router.tsx";
import { ServicesProvider } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import { EditorWindow } from "./EditorWindow.tsx";
import type { KeptRequest } from "./keptRequests.ts";

export default function KeptDrawing({ drawing: { name, app, base }, onClose }: { drawing: KeptRequest; onClose: () => void }) {
  return (
    <ServicesProvider value={app}>
      <PathBase.Provider value={base}>
        <EditorWindow
          start={{ title: "", kept: name, resolve: async () => "" }}
          close={(id, share) => {
            onClose();
            if (id) navigate(base + artifactPath(id) + (share ? "?do=share" : ""));
          }}
        />
      </PathBase.Provider>
    </ServicesProvider>
  );
}
