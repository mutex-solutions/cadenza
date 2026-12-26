/** Standalone chunk for the phone's WebView and a copy's page: registers openMedia on the CadenzaViewerLazy global. */
import { openMedia } from "./media.ts";

const w = window as unknown as { CadenzaViewerLazy?: Record<string, unknown> };
w.CadenzaViewerLazy = { ...w.CadenzaViewerLazy, media: { openMedia } };
