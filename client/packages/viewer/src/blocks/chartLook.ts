/** How a chart looks. It lives here, in the small viewer, because the phone's chart file is at its size limit. */
import { seriesColors, themeColors } from "../theme-colors.ts";

/** In px: a longer axis title is cut off, or it takes the room of the chart itself. */
const AXIS_TITLE_LIMIT = 240;

/**
 * The app's chart look, read from the viewer's CSS variables so a chart follows the theme.
 * @internal Exported for its tests.
 */
export function themedConfig(el: HTMLElement): Record<string, unknown> {
  const css = el.ownerDocument.defaultView?.getComputedStyle?.(el);
  const colors = themeColors(el);
  const { ink, muted, line } = colors;
  const font = css?.fontFamily || "system-ui, sans-serif";
  const axis = {
    domainColor: line,
    gridColor: line,
    gridDash: [2, 3],
    tickColor: line,
    labelColor: muted,
    titleColor: muted,
    labelFont: font,
    titleFont: font,
    labelFontSize: 11,
    titleFontSize: 11,
    titleFontWeight: 500,
    titleLimit: AXIS_TITLE_LIMIT,
  };
  return {
    background: "transparent",
    font,
    view: { stroke: null },
    mark: { color: ink },
    bar: { color: ink, cornerRadiusEnd: 2, discreteBandSize: { band: 0.55 } },
    line: { color: ink, strokeWidth: 2 },
    point: { color: ink, filled: true },
    area: { color: ink, opacity: 0.25 },
    arc: { stroke: colors.bg },
    axis,
    axisX: { labelAngle: 0, domain: true, ticks: false, grid: false },
    axisY: { domain: false, ticks: false, labelPadding: 6 },
    legend: { labelColor: muted, titleColor: muted, labelFont: font, titleFont: font },
    title: { color: ink, font, fontWeight: 600 },
    range: seriesColors(colors),
  };
}
