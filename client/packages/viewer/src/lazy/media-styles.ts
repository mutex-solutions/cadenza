/** How an opened picture looks. The colors are the viewer's own (styles.ts), which .cz-root gives. */
const CSS = `
.cz-over{position:fixed;inset:0;z-index:49;display:grid;place-items:center;background:rgb(10 10 10/.5);font-size:16px;touch-action:none;animation:cz-over .16s ease}
@keyframes cz-over{from{opacity:0}}
.cz-over-box{display:grid;grid-template-columns:minmax(0,1fr);grid-template-rows:auto auto minmax(9rem,1fr) auto auto auto;width:min(80rem,100% - 2rem);height:calc(100% - 2rem);overflow:auto;overscroll-behavior:contain;background:var(--_bg);color:var(--_text);border-radius:.875rem;box-shadow:0 0 0 1px var(--_line),0 .75rem 2rem rgb(0 0 0/.3);outline:0}
.cz-over-box>*{grid-column:1;min-width:0}
.cz-over-head{grid-row:1;display:flex;align-items:center;gap:.25rem .5rem;padding:.375rem .375rem .375rem 1rem;min-height:3rem}
.cz-over-head b{font-weight:600;font-size:.9375rem;font-variant-numeric:tabular-nums;white-space:nowrap}
.cz-over-head span{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden;flex:1;min-width:0;color:var(--_muted);font-size:.8125rem;overflow-wrap:anywhere}
:where(.cz-over) button{font:inherit;color:inherit;cursor:pointer;-webkit-tap-highlight-color:transparent}
.cz-over button:disabled{cursor:default}
.cz-over [hidden]{display:none}
.cz-over svg{width:1.25rem;height:1.25rem;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round;flex:none}
.cz-over-x{flex:none;display:grid;place-items:center;padding:0;width:2.75rem;height:2.75rem;border:0;border-radius:.5rem;background:none}
.cz-over-bar{grid-row:2;display:flex;flex-wrap:wrap;align-items:center;gap:.25rem .75rem;padding:.375rem 1rem;background:color-mix(in srgb,var(--_accent) 14%,var(--_bg));font-weight:600;font-size:.8125rem;line-height:1.25rem}
.cz-over-bar span{flex:1 1 9rem}
.cz-over-bar button{min-height:2.25rem;padding:0 .25rem;border:0;background:none;color:var(--_accent);font-weight:600;text-decoration:underline;text-underline-offset:.2em}
.cz-over-stage{grid-row:3;position:relative;overflow:hidden;margin:0 3.25rem;touch-action:none;user-select:none;-webkit-user-select:none;cursor:default}
.cz-over-plate{position:absolute;left:0;top:0;background:#fff;box-shadow:0 0 0 1px var(--_line);transform-origin:0 0}
.cz-over-plate.cz-dark{background:#17171b}
.cz-over-plate img{display:block;max-width:none;outline:0;border-radius:0;width:100%;height:100%;-webkit-user-drag:none;-webkit-touch-callout:none}
.cz-over-plate:not([style*=width]){visibility:hidden}
.cz-over-stage.cz-large .cz-over-plate{cursor:grab}
.cz-over-stage.cz-marking .cz-over-plate{cursor:crosshair}
.cz-marking .cz-over-plate .cz-pin{pointer-events:none}
.cz-over-stage video{position:absolute;inset:0;margin:auto;display:block;max-width:100%;max-height:100%;background:#17171b}
.cz-pin.cz-new,.cz-pin-rect.cz-new{background:var(--_bg);color:var(--_accent);border-color:var(--_accent)}
.cz-pin-rect.cz-new{background:color-mix(in srgb,var(--_accent) 14%,transparent)}
.cz-over-note{position:absolute;inset:0;margin:auto;display:grid;align-content:center;justify-items:center;gap:.5rem;max-width:18rem;padding:.5rem;text-align:center;font-size:.875rem;color:var(--_muted);cursor:default;overflow:auto}
.cz-over-note b{color:var(--_text)}
.cz-over .cz-button{min-height:2.5rem}
.cz-over-mid{grid-row:3;position:relative;pointer-events:none}
.cz-over-mid>*{pointer-events:auto}
.cz-over-nav{position:absolute;top:50%;margin-top:-1.375rem;width:2.75rem;height:2.75rem;display:grid;place-items:center;padding:0;border:0;border-radius:50%;background:var(--_surface);box-shadow:0 0 0 1px var(--_line)}
.cz-over-nav:disabled{opacity:.35}
.cz-over-prev{left:.25rem}.cz-over-next{right:.25rem}
.cz-over-zoom{position:absolute;right:.5rem;bottom:.5rem;display:flex;align-items:center;border-radius:.5rem;background:var(--_surface);box-shadow:0 0 0 1px var(--_line);font-size:.8125rem}
.cz-over-zoom button{min-width:2rem;height:2rem;min-height:0;padding:0 .25rem;border:0;background:none;font-weight:700}
.cz-over-zoom button:disabled{opacity:.4}
.cz-over-zoom .cz-over-fit{min-width:3rem;font-weight:400;font-variant-numeric:tabular-nums}
.cz-over-chip{position:absolute;left:50%;bottom:.5rem;transform:translateX(-50%);min-height:2.25rem;padding:0 .875rem;border:0;border-radius:1.25rem;background:var(--_text);color:var(--_bg);font-weight:600;font-size:.8125rem;white-space:nowrap}
.cz-over-cap{grid-row:4;margin:0;padding:.375rem 1rem .5rem;text-align:center;font-size:.9375rem;line-height:1.375rem;overflow-wrap:anywhere;max-height:6.9rem;overflow:auto;touch-action:pan-y}
.cz-over-cap .cz-chips{justify-content:center}
.cz-over-say{grid-row:5;margin:0;padding:.25rem 1rem .5rem;text-align:center;font-size:.8125rem;color:var(--_muted)}
.cz-over-say:empty{display:none}
.cz-over-acts{grid-row:6;position:relative;display:flex;justify-content:center;padding:.375rem .25rem max(.375rem,env(safe-area-inset-bottom));border-top:1px solid var(--_line);background:var(--_surface);touch-action:pan-y}
.cz-over-acts>button{position:relative;flex:none;display:grid;place-items:center;width:max(56px,3.5rem);height:max(44px,2.75rem);min-height:0;padding:0;border:0;border-radius:.625rem;background:none}
.cz-over-acts>button svg{width:1.5rem;height:1.5rem}
.cz-over-acts>button[aria-haspopup] svg{stroke-width:3.5}
.cz-over-acts button:disabled{opacity:.4}
.cz-over-acts button[aria-pressed=true]{background:color-mix(in srgb,var(--_accent) 14%,transparent);color:var(--_accent)}
.cz-over-hint{position:absolute;bottom:calc(100% + .5rem);left:50%;transform:translateX(-50%);z-index:1;padding:.25rem .625rem;border-radius:.375rem;background:var(--_text);color:var(--_bg);font-weight:600;font-size:.8125rem;line-height:1.25rem;white-space:nowrap;pointer-events:none;visibility:hidden}
.cz-over-acts>button:focus-visible .cz-over-hint{visibility:visible}
.cz-over-acts>button[aria-expanded=true] .cz-over-hint{visibility:hidden!important}
.cz-over-menu{position:absolute;bottom:calc(100% + .25rem);left:.5rem;right:.5rem;margin:0 auto;z-index:2;box-sizing:border-box;display:grid;width:fit-content;min-width:min(13rem,100% - 1rem);max-height:70vh;overflow:auto;padding:.25rem;border-radius:.75rem;background:var(--_bg);box-shadow:0 0 0 1px var(--_line),0 .5rem 1.5rem rgb(0 0 0/.3);touch-action:pan-y}
.cz-over-menu button{display:flex;align-items:center;gap:12px;min-height:max(44px,2.75rem);padding:.375rem 12px;border:0;border-radius:.5rem;background:none;text-align:left;font-weight:600;font-size:.9375rem;line-height:1.25rem}
.cz-over-menu button[aria-checked=true]::after{content:"✓";margin-left:auto}
@media (hover:hover){.cz-over-acts button:not(:disabled):hover,.cz-over-x:hover{background:color-mix(in srgb,var(--_text) 8%,transparent)}.cz-over-acts>button:hover .cz-over-hint{visibility:visible}}
@media (max-width:40rem){
.cz-over-box{width:100%;height:100%;border-radius:0;box-shadow:none;padding-top:env(safe-area-inset-top);box-sizing:border-box}
.cz-over-stage{margin:0 .75rem}
.cz-over-nav:not(:focus-visible){position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}
.cz-over-zoom{display:none}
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
