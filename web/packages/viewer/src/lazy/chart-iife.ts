/** Standalone chart chunk for the phone's WebView: registers renderChart on the CadenzaViewerLazy global. */
import { renderChart } from "./chart.ts";

const w = window as unknown as { CadenzaViewerLazy?: Record<string, unknown> };
w.CadenzaViewerLazy = { ...w.CadenzaViewerLazy, chart: { renderChart } };
