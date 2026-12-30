/** How a chart looks. It lives here, in the small viewer, because the phone's chart file is at its size limit. */
import { seriesColors, textScale, themeColors } from "../theme-colors.ts";

/** In px: a longer axis title is cut off, or it takes the room of the chart itself. */
const AXIS_TITLE_LIMIT = 240;

/** In px: in a narrower place the names of the series stand below the chart, not beside it. */
const NARROW = 480;

/**
 * The app's chart look, read from the viewer's CSS variables so a chart follows the theme.
 * @internal Exported for its tests.
 */
export function themedConfig(el: HTMLElement, spec?: unknown): Record<string, unknown> {
  const css = el.ownerDocument.defaultView?.getComputedStyle?.(el);
  const colors = themeColors(el);
  const { ink, muted, line } = colors;
  const font = css?.fontFamily || "system-ui, sans-serif";
  const scale = textScale(el);
  const size = Math.round(11 * scale);
  const narrow = el.clientWidth > 0 && el.clientWidth < NARROW * scale;
  const encoding = (spec as { encoding?: { row?: unknown; column?: unknown; x?: { type?: string } } } | null)?.encoding;
  const split = !!(encoding?.row || encoding?.column);
  // A split plot can be narrow even on a wide page. Leave one line of room for each category name.
  const categories = split && (encoding.x?.type === "nominal" || encoding.x?.type === "ordinal");
  const axis = {
    domainColor: line,
    gridColor: line,
    gridDash: [2, 3],
    tickColor: line,
    labelColor: muted,
    titleColor: muted,
    labelFont: font,
    titleFont: font,
    labelFontSize: size,
    titleFontSize: size,
    titleFontWeight: 500,
    titleLimit: AXIS_TITLE_LIMIT,
  };
  return {
    background: "transparent",
    font,
    view: { stroke: null, ...(split && { continuousHeight: 110, discreteWidth: { step: Math.max(20, size + 5) } }) },
    mark: { color: ink },
    bar: { color: ink, cornerRadiusEnd: 2, discreteBandSize: { band: 0.55 } },
    line: { color: ink, strokeWidth: 2 },
    point: { color: ink, filled: true },
    area: { color: ink, opacity: 0.25 },
    arc: { stroke: colors.bg },
    // Vega-Lite draws these in black, whatever the color of the other marks.
    text: { color: ink },
    rule: { color: ink },
    boxplot: { rule: { color: ink }, median: { color: colors.bg } },
    header: { labelColor: muted, titleColor: muted, labelFont: font, titleFont: font, labelFontSize: size, titleFontSize: size },
    axis,
    // Large names side by side would run into one another in a narrow place.
    axisX: { labelAngle: categories ? -90 : narrow && scale > 1.3 ? -45 : 0, domain: true, ticks: false, grid: false },
    axisY: { domain: false, ticks: false, labelPadding: 6 },
    legend: {
      labelColor: muted,
      titleColor: muted,
      labelFont: font,
      titleFont: font,
      labelFontSize: size,
      titleFontSize: size,
      labelLimit: 160 * scale,
      ...(narrow ? { orient: "bottom", direction: "vertical" } : {}),
    },
    title: { color: ink, font, fontWeight: 600, fontSize: Math.round(13 * scale) },
    range: seriesColors(colors),
  };
}
