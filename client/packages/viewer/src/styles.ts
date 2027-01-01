import { COMMENT_CSS } from "./comment-buttons.ts";

/** The viewer's styles. Colors come from --cz-* variables the app may set; light and dark defaults otherwise. */
const CSS = `
.cz-root{--_u:var(--cz-u,max(1px,.0625rem));--_bg:var(--cz-bg,#fff);--_surface:var(--cz-surface,#f6f7f9);--_line:var(--cz-line,#dfe3e8);--_text:var(--cz-text,#1b1f24);--_muted:var(--cz-muted,#5d6875);--_accent:var(--cz-accent,#0b6bcb);--_good:var(--cz-good,#1a7f4b);--_bad:var(--cz-bad,#c62828);--_warn:var(--cz-warn,#9a6700);--_mono:var(--cz-mono,ui-monospace,SFMono-Regular,Consolas,monospace);--_r:var(--cz-radius,10px);--_add:rgba(26,127,75,.12);--_del:rgba(198,40,40,.12);color:var(--_text);font:inherit;line-height:1.5;min-width:0}
@media (prefers-color-scheme:dark){.cz-root{--_bg:var(--cz-bg,#0f141b);--_surface:var(--cz-surface,#161d27);--_line:var(--cz-line,#2a3646);--_text:var(--cz-text,#e6edf5);--_muted:var(--cz-muted,#9aa7b6);--_accent:var(--cz-accent,#7cc4fa);--_good:var(--cz-good,#5fd3a0);--_bad:var(--cz-bad,#f28b8b);--_warn:var(--cz-warn,#f0c36a);--_add:rgba(95,211,160,.14);--_del:rgba(242,139,139,.14)}}
.cz-root *{box-sizing:border-box}
.cz-post{container-type:inline-size;position:relative}
.cz-track{display:flex;flex-direction:column;gap:20px}
.cz-attachment{min-width:0}
.cz-att-head{font-size:calc(12*var(--_u));color:var(--_muted);margin:0 0 8px;text-transform:uppercase;letter-spacing:.04em}
.cz-nav{display:none;align-items:center;justify-content:space-between;gap:8px;margin:0 0 8px}
.cz-counter{font-size:calc(13*var(--_u));color:var(--_muted)}
.cz-nav button,.cz-button{font:inherit;font-size:calc(14*var(--_u));border:1px solid var(--_line);background:var(--_surface);color:var(--_text);border-radius:8px;padding:6px 12px;min-height:36px;cursor:pointer}
.cz-nav button{min-width:44px;min-height:44px}
.cz-nav button:disabled{opacity:.4;cursor:default}
.cz-root :focus-visible{outline:2px solid var(--_accent);outline-offset:2px}
@container (max-width:719px){.cz-nav{display:flex}.cz-track{flex-direction:row;align-items:flex-start;height:var(--cz-strip-h,auto);overflow-x:auto;overflow-y:hidden;scroll-snap-type:x mandatory;gap:16px;scrollbar-width:none;overscroll-behavior-x:contain}.cz-track::-webkit-scrollbar{display:none}.cz-attachment{flex:0 0 100%;scroll-snap-align:start;scroll-snap-stop:always}}
@supports not (container-type:inline-size){@media (max-width:719px){.cz-nav{display:flex}.cz-track{flex-direction:row;align-items:flex-start;height:var(--cz-strip-h,auto);overflow-x:auto;overflow-y:hidden;scroll-snap-type:x mandatory;gap:16px}.cz-attachment{flex:0 0 100%;scroll-snap-align:start;scroll-snap-stop:always}}}
.cz-post[data-count="0"] .cz-nav,.cz-post[data-count="1"] .cz-nav{display:none}
.cz-slot{margin:0 0 28px;position:relative}
.cz-slot>h3{font-size:calc(15*var(--_u));font-weight:600;color:var(--_text);margin:0 0 10px;display:flex;align-items:first baseline;gap:8px}.cz-slot>h3[data-letter]::before{content:"[" attr(data-letter) "]";content:"[" attr(data-letter) "]" / "";flex:none;min-width:24px;font:600 calc(12*var(--_u))/1 var(--_mono);color:var(--_muted)}
.cz-place{margin:0 0 28px}.cz-slot+.cz-place{margin-top:-8px}.cz-place:empty{display:none}
.cz-md>:first-child{margin-top:0}.cz-md>:last-child{margin-bottom:0}
.cz-md,.cz-root p,.cz-root li{overflow-wrap:anywhere;min-width:0}
.cz-md,.cz-root :is(p,li,h1,h2,h3,h4,h5,h6,th,td,figcaption,.cz-metric-label){unicode-bidi:plaintext}
.cz-md pre{overflow-x:auto;padding:12px;border-radius:8px;background:var(--_surface)}
.cz-md :is(h1,h2,h3,h4,h5,h6){margin:1.5em 0 .5em;font-size:.9375em;line-height:1.35}.cz-md h1{font-size:1.25em}.cz-md h2{font-size:1.125em}.cz-md h3{font-size:1em}
.cz-md blockquote{margin:8px 0;padding-left:14px;border-left:3px solid var(--_line);color:var(--_muted)}.cz-md blockquote>:first-child{margin-top:0}.cz-md blockquote>:last-child{margin-bottom:0}
.cz-md hr{margin:24px 0;border:0;border-top:1px solid var(--_line)}
.cz-md p img{margin:8px 0}
.cz-md-scroll{overflow-x:auto;margin:12px 0}
.cz-md-scroll table{border-collapse:collapse;overflow-wrap:normal}
.cz-md th,.cz-md td{min-width:calc(7ch + 24px);padding:6px 12px;border:1px solid var(--_line);vertical-align:top}.cz-md th:not([align]){text-align:start}
.cz-md th{background:var(--_surface);font-weight:600}
.cz-md a,.cz-links a{color:var(--_accent)}
.cz-md pre,.cz-md code{font-family:var(--_mono);font-size:.9em}
.cz-md img{max-width:100%;height:auto}
:is(.cz-md,.post-summary,.cz-host-summary) ul:has(>li>input,>li>p>input){padding-inline-start:0}:is(.cz-md,.post-summary,.cz-host-summary) li:not(:has(>input,>p>input))>ul:has(>li>input,>li>p>input){padding-inline-start:1.5em}
:is(.cz-md,.post-summary,.cz-host-summary) li:has(>input,>p>input){list-style:none;padding-inline-start:1.6em}:is(.cz-md,.post-summary,.cz-host-summary) ul:has(>li>input,>li>p>input)>li:not(:has(>input,>p>input)){margin-inline-start:1.5em}
:is(.cz-md,.post-summary,.cz-host-summary) li input{appearance:none;box-sizing:border-box;width:1.1em;height:1.1em;float:inline-start;margin:.25em 0 0;margin-inline:-1.6em .5em;border:1.5px solid var(--muted,var(--cz-muted,#5d6875));border-radius:.2em;font:inherit;opacity:1}
:is(.cz-md,.post-summary,.cz-host-summary) li input:checked{forced-color-adjust:none;border-color:transparent;background:var(--pencil,var(--cz-accent,#0b6bcb))}
:is(.cz-md,.post-summary,.cz-host-summary) li input:checked::before{content:"";display:block;height:100%;background:var(--bg,var(--cz-bg,#fff));clip-path:polygon(16% 50%,28% 38%,43% 54%,73% 20%,85% 32%,43% 78%)}
:is(.cz-md,.post-summary,.cz-host-summary) li:has(>input:checked):not(:has(ul,ol)){color:var(--muted,var(--cz-muted,#5d6875));text-decoration:line-through}
.cz-callout{border:0;background:color-mix(in srgb,var(--_accent) 12%,var(--_surface));border-radius:var(--_r);padding:12px 14px}
.cz-tone-success{background:color-mix(in srgb,var(--_good) 13%,var(--_surface))}.cz-tone-success strong{color:var(--_good)}.cz-tone-warning{background:color-mix(in srgb,var(--_warn) 13%,var(--_surface))}.cz-tone-warning strong{color:var(--_warn)}.cz-tone-danger{background:color-mix(in srgb,var(--_bad) 12%,var(--_surface))}.cz-tone-danger strong{color:var(--_bad)}
.cz-list,.cz-checklist,.cz-links{margin:0;padding-left:max(20px,1.25em)}
.cz-list li+li,.cz-checklist li+li,.cz-links li+li{margin-top:4px}
.cz-checklist{list-style:none;padding:6px 14px;border:1px solid var(--_line);border-radius:var(--_r);background:var(--_surface)}
.cz-checklist li{display:flex;gap:10px;align-items:flex-start;padding:8px 0}.cz-checklist li+li{border-top:1px dashed var(--_line)}
.cz-check{flex:0 0 1.5em;height:1.5em;border:1.5px solid var(--_muted);border-radius:4px;font-size:calc(12*var(--_u));line-height:calc(15*var(--_u));text-align:center;margin-top:3px;color:var(--_bg)}
.cz-checklist li[data-done="true"] .cz-check{background:var(--_text);border-color:var(--_text)}
.cz-checklist li[data-done="true"] .cz-md{color:var(--_muted);text-decoration:line-through}
.cz-visually-hidden{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
/* A chart's values and a diagram's connections are only for who hears the page: they are neither copied nor printed. */
.cz-chart-words{-webkit-user-select:none;user-select:none}@media print{.cz-chart-words{display:none}}
.cz-pick-area{position:relative;display:block;max-width:100%}
.cz-image:has(img){width:fit-content}
.cz-image img{display:block;max-width:100%;height:auto;border-radius:var(--_r);outline:1px solid var(--_line);outline-offset:-1px;background:var(--_surface);cursor:zoom-in}
.cz-gallery{display:flex;gap:12px;overflow-x:auto;scroll-snap-type:x mandatory;padding-bottom:4px}.cz-gallery[tabindex="0"]{overscroll-behavior-x:contain}
.cz-gallery-item{margin:0;min-width:0;flex:0 0 min(85%,420px);scroll-snap-align:start;scroll-snap-stop:always}
figcaption{font-size:calc(13*var(--_u));color:var(--_muted);margin-top:6px}
.cz-compare-block{margin:0}
.cz-compare{display:grid;grid-template-columns:minmax(0,auto);overflow:hidden;border-radius:var(--_r);border:1px solid var(--_line)}
.cz-compare>.cz-image{grid-area:1/1;width:auto}
.cz-compare img{outline:0;border-radius:0;min-width:100%}
.cz-compare-line,.cz-tag{z-index:1}
.cz-compare-line{grid-area:1/1;justify-self:start;margin-left:var(--cz-split,50%);width:2px;background:#fff;box-shadow:0 0 0 1px rgba(0,0,0,.3);pointer-events:none}
.cz-tag{grid-area:1/1;align-self:start;justify-self:start;margin:8px;font-size:calc(11*var(--_u));padding:2px 6px;border-radius:4px;background:rgba(0,0,0,.6);color:#fff;pointer-events:none}
.cz-tag-after{justify-self:end}
.cz-compare-range{width:100%;margin:8px 0 0;accent-color:var(--_accent)}
.cz-video-wrap video{display:block;width:100%;max-height:70vh;border-radius:var(--_r);background:#000}
.cz-video-box{position:relative;width:fit-content}
.cz-video-wrap .cz-video-box{width:auto}
.cz-play{position:absolute;inset:0;width:100%;border:0;padding:0;border-radius:var(--_r);background:none;cursor:pointer}
.cz-play::before{content:"";position:absolute;left:50%;top:50%;width:56px;height:56px;margin:-28px;border-radius:50%;background:rgb(255 255 255/.92);box-shadow:0 1px 6px rgb(0 0 0/.35)}
.cz-play::after{content:"";position:absolute;left:50%;top:50%;margin:-11px 0 0 -7px;border-style:solid;border-width:11px 0 11px 18px;border-color:transparent transparent transparent #0c0c0e}
.cz-picking .cz-play{cursor:crosshair}
.cz-video-bar{display:flex;align-items:center;justify-content:flex-end;gap:12px;flex-wrap:wrap;margin-top:8px}
.cz-chips{display:flex;flex-wrap:wrap;gap:6px;margin-top:6px}
.cz-source{font-family:var(--_mono);font-size:calc(12*var(--_u));background:var(--_surface);border:1px solid var(--_line);border-radius:var(--_r);padding:10px;overflow:auto;max-height:320px;margin:0;white-space:pre}
.cz-note{font-size:calc(12*var(--_u));color:var(--_muted);margin:4px 0}
.cz-chart-canvas,.cz-diagram-canvas{overflow-x:auto}
.cz-chart-canvas,.cz-chart-canvas.vega-embed{display:block;width:100%;box-sizing:border-box;padding:16px 16px 10px;border:1px solid var(--_line);border-radius:var(--_r)}
.cz-chart-canvas svg,.cz-diagram-canvas svg{max-width:100%;height:auto}
.cz-table-wrap{overflow-x:auto;border:1px solid var(--_line);border-radius:var(--_r)}
.cz-table-wrap:focus-visible,.cz-md-scroll:focus-visible,.cz-diagram-canvas:focus-visible{outline:2px solid var(--cz-accent,var(--pencil,var(--_accent)));outline-offset:-2px}
.cz-table{border-collapse:collapse;width:100%;font:calc(13*var(--_u))/1.5 var(--_mono)}
.cz-table th,.cz-table td{padding:9px 12px;border-bottom:1px solid var(--_line);text-align:start;vertical-align:top}
.cz-table th{background:var(--_surface);font-weight:500;font-size:calc(12*var(--_u));color:var(--_muted)}
.cz-table tr:last-child td{border-bottom:0}
.cz-table-file,.cz-text-file{margin-top:8px}.cz-table-file .cz-table-wrap{max-height:480px;overflow:auto}
.cz-text-file pre{margin:0;padding:12px;max-height:480px;overflow:auto;border:1px solid var(--_line);border-radius:var(--_r);background:var(--_surface);font:calc(13*var(--_u))/1.55 var(--_mono);white-space:pre-wrap;overflow-wrap:anywhere}
.cz-table .cz-num{text-align:right;font-variant-numeric:tabular-nums}
.cz-metrics{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,calc(140*var(--_u))),1fr));border:1px solid var(--_line);border-radius:var(--_r);background:var(--_surface);overflow:hidden}
.cz-metric{padding:14px 12px 14px 14px;box-shadow:-1px 0 0 var(--_line),0 -1px 0 var(--_line);display:flex;flex-direction:column;gap:2px;min-width:0;overflow-wrap:anywhere}
.cz-metric-label{font-size:calc(12*var(--_u));color:var(--_muted)}
.cz-metric-value{margin-top:auto;font-size:calc(27*var(--_u));line-height:1.26;font-weight:600;letter-spacing:-.02em;font-variant-numeric:tabular-nums}
/* Two columns: an odd last figure takes the whole row. */
@container (max-width:421px){.cz-metric:last-child:nth-child(odd){grid-column:1/-1}}
.cz-unit{font-size:calc(14*var(--_u));font-weight:500;color:var(--_muted)}
.cz-metric-change{font-size:calc(12*var(--_u));color:var(--_muted);display:flex;gap:6px;flex-wrap:wrap}
.cz-good .cz-delta{color:var(--_good);font-weight:600}.cz-bad .cz-delta{color:var(--_bad);font-weight:600}
.cz-code{border:1px solid var(--_line);border-radius:var(--_r);overflow:hidden;background:var(--_surface)}
.cz-code-head{display:flex;justify-content:space-between;gap:8px;padding:6px 10px;border-bottom:1px solid var(--_line);font-size:calc(12*var(--_u));color:var(--_muted);font-family:var(--_mono)}
.cz-filename{min-width:0;overflow-wrap:anywhere}.cz-lang{flex:none}
.cz-code-body{overflow-x:auto;max-height:70vh}
.cz-lines{width:max-content;min-width:100%;tab-size:4;font-family:var(--_mono);font-size:calc(12.5*var(--_u));line-height:1.6}
.cz-line{display:flex;position:relative}
.cz-line>span{white-space:pre;padding:0 8px}
.cz-line>.cz-ln{flex:none;box-sizing:content-box;width:calc(var(--cz-digits,3)*1ch);padding:0 4px 0 8px}
.cz-ln{text-align:right;color:var(--_muted);user-select:none}.cz-diff-add .cz-ln,.cz-diff-del .cz-ln{color:color-mix(in srgb,var(--_muted) 30%,var(--_text))}
.cz-line>.cz-sign{flex:none;padding:0 0 0 4px;user-select:none}
.cz-line-text{flex:1 0 auto;position:relative}
@container (max-width:719px){.cz-lines{tab-size:2}}
.cz-diff-add{background:var(--_add)}.cz-diff-del{background:var(--_del)}
.cz-diff-sep{padding:2px 10px;color:var(--_muted);background:var(--_bg);white-space:pre;font-family:var(--_mono);font-size:calc(12*var(--_u))}
.cz-file{display:flex;align-items:center;gap:12px;flex-wrap:wrap;border:1px solid var(--_line);border-radius:var(--_r);padding:10px 12px;background:var(--_surface)}
.cz-file-icon{font:600 calc(11*var(--_u)) var(--_mono);border:1px solid var(--_line);border-radius:6px;padding:8px 6px;color:var(--_muted)}
.cz-file-info{display:flex;flex-direction:column;min-width:0;flex:1 1 9em}
.cz-file:has(>.cz-comment)>.cz-file-info{flex-basis:6em}
.cz-file-name{overflow-wrap:anywhere}
.cz-file-meta,.cz-file-status{font-size:calc(12*var(--_u));color:var(--_muted)}
.cz-file-status:empty{position:absolute}
.cz-page{position:relative}
.cz-page iframe{display:block;width:100%;height:var(--cz-page-h,var(--cz-tall,70vh));border:0}
.cz-page.cz-measuring{min-height:48px}
.cz-page.cz-measuring iframe{position:absolute;inset:0 0 auto;opacity:0;pointer-events:none}
.cz-page-line{display:flex;justify-content:flex-end;align-items:center;gap:8px;margin-top:8px;padding-bottom:4px}
.cz-page-line[hidden],.cz-page-line [hidden]{display:none}
.cz-page-line .cz-button{position:relative;font-size:calc(13*var(--_u));padding:3px 10px;color:var(--_muted);background:none}
.cz-page-line .cz-button::after{content:"";position:absolute;inset:-4px 0}
.cz-page-line .cz-button:focus-visible{outline-offset:-2px}
.cz-page-hold{visibility:hidden}
.cz-webpage>.cz-note{margin:8px 0 0}
.cz-webpage.cz-fullscreen{position:fixed;inset:0;z-index:1000;display:flex;flex-direction:column;background:var(--_bg)}
.cz-webpage.cz-fullscreen .cz-page{flex:1;min-height:0}
.cz-webpage.cz-fullscreen .cz-page iframe{height:100%}
.cz-webpage.cz-fullscreen .cz-page-line{order:-1;display:flex;margin:0;padding:6px;border-bottom:1px solid var(--_line);background:var(--_surface)}
.cz-webpage.cz-fullscreen .cz-page-line .cz-button{min-height:44px;font-size:calc(14*var(--_u));color:var(--_text)}
.cz-webpage.cz-fullscreen>.cz-note{display:none}
.cz-overlay{position:absolute;inset:0;display:none;cursor:crosshair}
.cz-lost{display:flex;flex-wrap:wrap;align-items:center;gap:0 4px;padding-bottom:4px}.cz-lost .cz-button{margin-inline-start:12px;min-height:44px}.cz-pick-area:has(>.cz-lost)>:is(.cz-pin,.cz-pin-rect){display:none}
.cz-loading,.cz-unavailable{color:var(--_muted);font-size:calc(14*var(--_u));padding:12px;margin:0}
.cz-page>.cz-loading{padding:12px 0}
.cz-choices{display:grid;gap:10px}
.cz-choice{border:1px solid var(--_line);border-radius:var(--_r);padding:10px 12px}
.cz-choice h4{margin:0 0 4px;font-size:calc(15*var(--_u))}
.cz-choice ul{margin:2px 0 0;padding-left:max(18px,1.25em)}
.cz-points-label{font-size:calc(12*var(--_u));font-weight:600;color:var(--_muted)}
.cz-pros .cz-points-label{color:var(--_good)}.cz-cons .cz-points-label{color:var(--_bad)}
.cz-pickbar{display:none;position:sticky;top:0;z-index:20;align-items:center;justify-content:space-between;gap:8px;padding:4px 4px 4px 12px;margin:0 0 8px;border-radius:var(--_r);background:var(--_accent);color:var(--_bg);font-size:calc(14*var(--_u))}
.cz-pickbar button{min-height:44px;padding:0 16px;border-radius:var(--_r);background:var(--_bg);color:var(--_text);border:0}
.cz-picking .cz-pickbar{display:flex}
.cz-picking .cz-overlay{display:block}
.cz-picking .cz-slot,.cz-picking .cz-attachment{cursor:crosshair}
.cz-picking .cz-slot:hover{outline:1px dashed var(--_accent);outline-offset:4px}
.cz-picking .cz-line:hover{background:rgba(127,127,127,.18)}
.cz-picking img{cursor:crosshair}
.cz-marker{font:600 calc(11*var(--_u))/1 system-ui,sans-serif;background:var(--_accent);color:var(--_bg);border:2px solid var(--_bg);border-radius:999px;min-width:2em;height:2em;padding:0 6px;display:inline-flex;align-items:center;justify-content:center;cursor:pointer;box-shadow:0 1px 3px rgba(0,0,0,.3)}
.cz-pin{position:absolute;transform:translate(-50%,-50%);z-index:5}
.cz-pin-rect{position:absolute;border:2px solid var(--_accent);border-radius:4px;pointer-events:none;z-index:4}
.cz-paging>.cz-slot{display:none}
.cz-line-text .cz-marker{position:absolute;right:4px;top:50%;transform:translateY(-50%);height:calc(18em/11);min-width:calc(18em/11)}
`;

/** Adds the viewer's styles to the document once. */
export function injectStyles(doc: Document = document): void {
  if (doc.getElementById("cz-viewer-styles")) return;
  const style = doc.createElement("style");
  style.id = "cz-viewer-styles";
  style.textContent = CSS + COMMENT_CSS;
  (doc.head ?? doc.documentElement).appendChild(style);
}
