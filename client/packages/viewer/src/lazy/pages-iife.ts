/** Standalone pages chunk for the phone's WebView and a copy's page: registers openPages on the CadenzaViewerLazy global. */
import { openPages } from "./pages.ts";

const w = window as unknown as { CadenzaViewerLazy?: Record<string, unknown> };
w.CadenzaViewerLazy = { ...w.CadenzaViewerLazy, pages: { openPages } };
