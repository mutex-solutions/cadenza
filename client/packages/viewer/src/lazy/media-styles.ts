/** How an opened picture looks. The colors are the viewer's own (styles.ts), which .cz-root gives. */
const CSS = `
.cz-over{position:fixed;inset:0;z-index:49;display:grid;place-items:center;background:rgb(10 10 10/.5);font-size:16px;touch-action:none;animation:cz-over .16s ease}
@keyframes cz-over{from{opacity:0}}
.cz-over-box{display:grid;grid-template-columns:minmax(0,1fr);grid-template-rows:auto minmax(9rem,1fr) auto auto;width:min(80rem,100% - 2rem);height:calc(100% - 2rem);box-sizing:border-box;padding:env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);overflow:auto;overscroll-behavior:contain;container-type:inline-size;background:var(--_bg);color:var(--_text);border-radius:.875rem;box-shadow:0 0 0 1px var(--_line),0 .75rem 2rem rgb(0 0 0/.3);outline:0}
.cz-over .cz-over-box:focus-visible{outline:0}
.cz-over-box>*{grid-column:1;min-width:0}
.cz-over-head{grid-row:1;position:relative;z-index:1;display:flex;align-items:center;gap:12px;padding:8px 10px;--tap:clamp(44px,2.75rem,88px)}
.cz-over-head[inert]{visibility:hidden}
:where(.cz-over) button{font:inherit;color:inherit;cursor:pointer;-webkit-tap-highlight-color:transparent}
.cz-over button:disabled{cursor:default}
.cz-over [hidden]{display:none}
.cz-over svg{width:1.25rem;height:1.25rem;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round;flex:none}
.cz-over-head button{display:grid;place-items:center;padding:0;border:0;border-radius:.625rem;background:none}
.cz-over-acts>button,.cz-over-zoom button,.cz-over-x{flex:none;width:max(46px,var(--tap));height:var(--tap)}
.cz-over-head svg{width:clamp(20px,1.25rem,40px);height:auto}
.cz-over-head .cz-over-x{width:var(--tap);border-radius:50%;background:color-mix(in srgb,var(--_text) 7%,var(--_bg))}
.cz-over-bar{grid-row:1;display:flex;flex-wrap:wrap;align-items:center;gap:0 .5rem;padding:0 .625rem 0 1rem;background:color-mix(in srgb,var(--_accent) 14%,var(--_bg));font-weight:600;font-size:.8125rem;line-height:1.25rem}
.cz-over-bar span{flex:1 1 auto}
.cz-over-bar button{min-width:2.75rem;min-height:2.75rem;margin-left:-.375rem;padding:0 .375rem;border:0;background:none;color:var(--_accent);font-weight:600;text-decoration:underline;text-underline-offset:.2em}
.cz-over-stage{grid-row:2;position:relative;overflow:hidden;margin:0 3.25rem;touch-action:none;user-select:none;-webkit-user-select:none;cursor:default}
.cz-over-plate{position:absolute;left:0;top:0;background:#fff;box-shadow:0 0 0 1px var(--_line);transform-origin:0 0}
.cz-over-plate.cz-dark{background:#17171b}
.cz-over .cz-over-plate img{display:block;max-width:none;outline:0;border-radius:0;width:100%;height:100%;-webkit-user-drag:none;-webkit-touch-callout:none}
.cz-over-plate:not([style*=width]){visibility:hidden}
.cz-over-stage.cz-large .cz-over-plate{cursor:grab}
.cz-over-stage.cz-marking .cz-over-plate{cursor:crosshair}
.cz-marking .cz-over-plate .cz-pin{pointer-events:none}
.cz-over-stage video{position:absolute;inset:0;margin:auto;display:block;max-width:100%;max-height:100%;background:#17171b}
.cz-over-plate .cz-pin{left:clamp(15px,var(--x),100% - 15px);top:clamp(15px,var(--y),100% - 15px)}
.cz-pin.cz-new,.cz-pin-rect.cz-new{background:var(--_bg);color:var(--_accent);border-color:var(--_accent)}
.cz-pin-rect.cz-new{background:color-mix(in srgb,var(--_accent) 14%,transparent)}
.cz-over-note{position:absolute;inset:0;margin:auto;display:grid;align-content:center;justify-items:center;gap:.5rem;max-width:18rem;padding:.5rem;text-align:center;font-size:.875rem;color:var(--_muted);cursor:default;overflow:auto}
.cz-over-note b{color:var(--_text)}
.cz-over .cz-button{min-height:2.75rem;font-size:.875rem}
.cz-over-mid{grid-row:2;position:relative;pointer-events:none}
.cz-over-mid>*{pointer-events:auto}
.cz-over-nav{position:absolute;top:50%;margin-top:-1.375rem;width:2.75rem;height:2.75rem;display:grid;place-items:center;padding:0;border:0;border-radius:50%;background:var(--_surface);box-shadow:0 0 0 1px var(--_line)}
.cz-over-nav:disabled{opacity:.35}
.cz-over-prev{left:.25rem}.cz-over-next{right:.25rem}
.cz-over-zoom{flex:none;display:flex}
.cz-over-zoom button:disabled{opacity:.4}
.cz-over-moments{grid-row:3;max-height:7.9rem;overflow:auto;touch-action:pan-y}
.cz-over-moments.cz-chips{justify-content:center;gap:.75rem .5rem;margin:.5rem}
.cz-over-moments .cz-marker{position:relative;height:auto;min-height:2rem;padding:0 .75rem;border-radius:1rem;font-size:.875rem}
.cz-over-moments .cz-marker::after{content:"";position:absolute;inset:-.375rem -.125rem}
.cz-over-say{grid-row:4;margin:0;padding:.25rem 1rem .5rem;text-align:center;font-size:.8125rem;color:var(--_muted)}
.cz-over-say:empty{display:none}
.cz-over-acts{flex:1;min-width:0;display:flex}
.cz-over-acts>button{position:relative}
.cz-over-acts>button[aria-expanded] svg{stroke-width:3.5}
.cz-over-acts button:disabled{opacity:.4}
.cz-over-acts button[aria-pressed=true]{background:color-mix(in srgb,var(--_accent) 14%,transparent);color:var(--_accent)}
.cz-over-hint{position:absolute;top:calc(100% + .5rem);left:0;z-index:1;padding:.25rem .625rem;border-radius:.375rem;background:var(--_text);color:var(--_bg);font-weight:600;font-size:.8125rem;line-height:1.25rem;width:max-content;max-width:50vw;overflow-wrap:anywhere;pointer-events:none;visibility:hidden}
.cz-over-menu{position:absolute;top:100%;left:10px;box-sizing:border-box;width:min(20rem,100% - 20px);max-height:calc(100vh - var(--tap) - 40px - env(safe-area-inset-top) - env(safe-area-inset-bottom));overflow:auto;overscroll-behavior:contain;padding:.25rem;border-radius:.75rem;background:var(--_bg);box-shadow:0 0 0 1px var(--_line),0 .5rem 1.5rem rgb(0 0 0/.18);touch-action:pan-y;overflow-wrap:anywhere}
.cz-over-details{display:grid;gap:.25rem;padding:.5rem .625rem;font-size:.9375rem;line-height:1.4}
.cz-over-details span{color:var(--_muted);font-size:.875rem}
.cz-over-menu [role=menu]:not([hidden])+.cz-over-details{border-top:1px solid var(--_line);margin-top:.25rem}
.cz-over-menu button{display:flex;width:100%;align-items:center;gap:12px;min-height:max(44px,2.75rem);padding:.375rem 12px;border:0;border-radius:.5rem;background:none;text-align:left;font-weight:600;font-size:.9375rem;line-height:1.25rem}
.cz-over-menu button[aria-checked=true]::after{content:"✓";margin-left:auto}
@media (hover:hover){.cz-over-acts button:not(:disabled):hover,.cz-over-x:hover,.cz-over-zoom button:not(:disabled):hover{background:color-mix(in srgb,var(--_text) 12%,transparent)}.cz-over-acts>button:hover:not(.cz-used) .cz-over-hint{visibility:visible;transition:visibility 0s .4s}}
@container (max-width:18rem){.cz-over-bar{padding-top:.375rem}.cz-over-bar span{flex-basis:100%}}
@media (max-width:40rem){
.cz-over-box{width:100%;height:100%;border-radius:0;box-shadow:none}
.cz-over-stage{margin:0 .75rem}
.cz-over-nav:not(:focus-visible){position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}
.cz-over-zoom:not(.cz-tall),.cz-over-zoom button:not(.cz-over-fit){display:none}
}
@media (prefers-reduced-motion:reduce){.cz-over{animation:none}}
`;
export function injectMediaStyles(doc: Document): void {
  if (doc.getElementById("cz-media-styles")) return;
  const style = doc.createElement("style");
  style.id = "cz-media-styles";
  style.textContent = CSS;
  doc.head.append(style);
}
