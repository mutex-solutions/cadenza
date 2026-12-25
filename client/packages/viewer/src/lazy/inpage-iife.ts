/** Standalone chunk for the phone's WebView and a copy's page: registers inPage on the CadenzaViewerLazy global. */
import { inPage } from "./inpage.ts";

const w = window as unknown as { CadenzaViewerLazy?: Record<string, unknown> };
w.CadenzaViewerLazy = { ...w.CadenzaViewerLazy, inpage: { inPage } };
