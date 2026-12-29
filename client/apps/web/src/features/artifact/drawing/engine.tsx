// The canvas and the two exports use the same restored elements and white page.
import {
  Excalidraw,
  convertToExcalidrawElements,
  MainMenu,
  restoreElements,
  getNonDeletedElements,
  getCommonBounds,
  exportToSvg,
  exportToBlob,
  hashElementsVersion,
  FONT_FAMILY,
} from "@excalidraw/excalidraw";
import "@excalidraw/excalidraw/index.css";
import { useEffect, useRef } from "react";
import type { AppState, ExcalidrawImperativeAPI } from "@excalidraw/excalidraw/types";
import type { Services } from "../../../app/services.tsx";

import { boardMenu } from "./boardMenu.ts";
import { placeShape } from "./placeShape.ts";
import { data, type Scene } from "./scene.ts";

export function Canvas({
  theme,
  paper,
  scene,
  change,
  link,
  mark,
  rejectPhoto,
}: {
  theme: "light" | "dark";
  /** The board's colour, before the editor turns it dark. Saved pictures stay on white. */
  paper: string;
  scene: Scene;
  change: (s: Scene) => void;
  link: (url: string) => void;
  /** A shape to select and show. */
  mark?: { id: string };
  rejectPhoto?: () => void;
}) {
  const api = useRef<ExcalidrawImperativeAPI | null>(null);
  const last = useRef<number | undefined>(undefined);
  const view = useRef<AppState | undefined>(undefined);
  const fit = useRef(true);
  const fitting = useRef(false);
  useEffect(() => {
    api.current?.updateScene({ appState: { viewBackgroundColor: paper } });
  }, [paper]);
  useEffect(() => {
    const shape = mark && api.current?.getSceneElements().find((e) => e.id === mark.id);
    if (!shape) return;
    api.current?.updateScene({ appState: { selectedElementIds: { [shape.id]: true } } });
    api.current?.scrollToContent(shape);
  }, [mark]);
  const board = (
    <Excalidraw
      theme={theme}
      // The board takes the keys from the start, unless something in the window already has them.
      // eslint-disable-next-line jsx-a11y/no-autofocus -- the window opened for the board, and has the focus itself until then
      autoFocus={document.activeElement?.matches(".draw-page")}
      excalidrawAPI={(ready) => {
        api.current = ready;
      }}
      initialData={{
        ...scene,
        scrollToContent: true,
        appState: { currentItemFontFamily: FONT_FAMILY.Nunito, viewBackgroundColor: paper },
      }}
      aiEnabled={false}
      validateEmbeddable={() => false}
      onPaste={(data, event) => {
        if (rejectPhoto && (event?.clipboardData?.files.length || data.elements?.some((e) => e.type === "image"))) {
          rejectPhoto();
          return false;
        }
        return true;
      }}
      UIOptions={{
        tools: { image: !rejectPhoto },
        canvasActions: {
          changeViewBackgroundColor: false,
          loadScene: false,
          saveToActiveFile: false,
          export: false,
          toggleTheme: false,
          saveAsImage: false,
        },
      }}
      onLinkOpen={(e, event) => {
        event.preventDefault();
        if (e.link && /^(https?:|mailto:)/i.test(e.link)) link(e.link);
      }}
      onChange={(all, state, files) => {
        const elements = getNonDeletedElements(all);
        // Follow the available space (rotation or a save conflict), until the writer pans or zooms.
        const before = view.current;
        const resized = !before || before.width !== state.width || before.height !== state.height;
        if (
          !resized &&
          !fitting.current &&
          (before.scrollX !== state.scrollX || before.scrollY !== state.scrollY || before.zoom.value !== state.zoom.value)
        )
          fit.current = false;
        view.current = state;
        fitting.current = fit.current && resized && elements.length > 0;
        if (fitting.current) api.current?.scrollToContent(elements, { fitToViewport: true, viewportZoomFactor: 0.85, maxZoom: 1 });
        const key = hashElementsVersion(elements);
        if (last.current !== undefined && key !== last.current) change({ elements, files });
        last.current = key;
      }}
    >
      <MainMenu>
        <MainMenu.DefaultItems.ClearCanvas />
      </MainMenu>
    </Excalidraw>
  );
  return (
    <div ref={boardMenu} style={{ height: "100%" }} onKeyDownCapture={(event) => placeShape(event, api.current)}>
      {board}
    </div>
  );
}
// The server takes a picture up to 3 MB.
const SVG_LIMIT = 3 * 1024 * 1024;
const fits = (svg: string) => new Blob([svg]).size <= SVG_LIMIT;
/** Hundredths of a pixel don't show, and are most of a large picture. */
const short = (svg: string) =>
  svg.replace(/ d="[^"]*"/g, (d) => d.replace(/-?\d+\.\d{3,}(?![\d.]*e)/g, (n) => String(Math.round(Number(n) * 100) / 100)));
export async function pictures(scene: Scene) {
  const words = scene.elements.flatMap((e) => (e.type === "text" ? [e.text] : [])).join("");
  if (words) await document.fonts.load("20px Nunito", words);
  const elements = getNonDeletedElements(restoreElements(scene.elements, null, { refreshDimensions: true })).map((e) => ({
    ...e,
    link: null,
  }));
  const [x, y, right, bottom] = elements.length ? getCommonBounds(elements) : ([0, 0, 1, 1] as const);
  const box: [number, number, number, number] = [x - 24, y - 24, right - x + 48, bottom - y + 48];
  const opts = {
    elements,
    files: scene.files,
    exportPadding: 24,
    appState: { viewBackgroundColor: "#ffffff", exportBackground: true, exportEmbedScene: false },
  };
  async function svg(dark: boolean) {
    // The drawing's own size: without a scale, the editor takes that of the screen it was saved on.
    const el = await exportToSvg({ ...opts, appState: { ...opts.appState, exportWithDarkMode: dark, exportScale: 1 } });
    // Empty editor metadata is not a picture and is outside the server’s static SVG subset.
    el.querySelector("metadata")?.remove();
    for (const style of el.querySelectorAll("style"))
      style.textContent = style.textContent?.replace(/url\((?!['"]?data:)[^)]*\)/g, "local(sans-serif)") ?? "";
    const text = short(new XMLSerializer().serializeToString(el));
    return fits(text) ? text : flat(dark);
  }
  // Too much to draw line by line: the same picture as pixels, in the same box.
  // Dark is one filter over it, as on the editor's own dark SVG: its dark
  // pixels filter every shape by itself, which takes a minute. A drawing with
  // photos stays light, or they would turn negative.
  async function flat(dark: boolean) {
    const [, , width, height] = box;
    const filter = dark && !elements.some((e) => e.type === "image") ? ' filter="invert(93%) hue-rotate(180deg)"' : "";
    for (const side of [2560, 1800, 1200, 800]) {
      const blob = await exportToBlob({
        ...opts,
        mimeType: "image/webp",
        quality: 0.85,
        maxWidthOrHeight: Math.min(side, Math.ceil(Math.max(width, height) * 2)),
      });
      const text = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}"${filter}><image width="${width}" height="${height}" href="${await data(blob)}"/></svg>`;
      if (fits(text)) return text;
    }
    throw Error();
  }
  const light = await svg(false),
    dark = await svg(true);
  const raster = () =>
    exportToBlob({
      ...opts,
      mimeType: "image/png",
      maxWidthOrHeight: Math.min(2560, Math.ceil(Math.max(box[2], box[3]) * 2)),
    });
  return {
    png: raster,
    light,
    dark,
    async upload(send: Services["upload"]) {
      const blob = await raster();
      const [png, svg, svg_dark] = await send([
        new File([blob], "drawing.png", { type: "image/png" }),
        new File([light], "drawing.svg"),
        new File([dark], "drawing-dark.svg"),
      ]);
      if (!png || !svg || !svg_dark) throw Error();
      return { png, svg, svg_dark, box };
    },
  };
}

export async function convert(source: string): Promise<Scene> {
  const { parseMermaidToExcalidraw } = await import("@excalidraw/mermaid-to-excalidraw");
  const result = await parseMermaidToExcalidraw(source);
  const elements = convertToExcalidrawElements(result.elements).map((e) =>
    e.type === "text" ? { ...e, fontFamily: FONT_FAMILY.Nunito } : e,
  );
  if (!elements.length || elements.every((e) => e.type === "image")) throw Error();
  return { elements, files: result.files ?? {} };
}
