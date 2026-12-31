# @cadenza/note-editor

The editor for canvases: Markdown that looks finished while it is typed, on
CodeMirror 6. No framework, no network. The web app imports its source; the
phone loads it as one HTML file inside a WebView. The pages around it are not
in this package.

## Map

- `src/index.ts`, `src/types.ts`: the interface (`createNoteEditor`,
  `NoteEditor`, `joinNote`, `splitNote`). Text in, text out, byte for byte.
- `src/editor.ts`: the editor behind the interface.
- `src/md.ts`, `src/fences.ts`: what kind of line a line is. A scanner, not a
  parser; it never changes the text.
- `src/live.ts`, `src/widgets.ts`, `src/look.ts`, `src/tables.ts`: what is drawn: marks hidden
  away from the caret, tick boxes, pictures, colours and sizes from the tokens.
- `src/version.ts`, `src/apply.ts`: bringing in another version of the text
  with the caret, the scroll place and undo kept.
- `src/blocks.ts`, `src/marks.ts`, `src/keys.ts`, `src/moves.ts`: checklists, tables and pictures,
  bold and italic, and the key list. No button removes selected words (`buttons.test.ts`).
- `src/here.ts`, `src/pairs.ts`, `src/stars.ts`: what the caret stands in (a checklist item, bold, italic), read once at each move.
- `src/finishedWords.ts`: Undo takes one word back, also one a keyboard hands over whole.
- `src/wordAndReturn.ts`: on Android, a word a keyboard replaces right before Return.
- `src/find.ts`, `src/vim.ts`: Find and Vim keys, loaded only when asked for.
- `src/phone/`: the WebView page (`main.ts`, `page.html`) and its messages
  (`bridge.ts`, the `./phone` entry the app imports).
- `src/chunks.ts`: how a web build splits the editor (the `./chunks` entry).
- `src/test/`, `e2e/`: the test page and the browser tests.

## Commands

```sh
pnpm --filter @cadenza/note-editor test    # unit tests
pnpm --filter @cadenza/note-editor build   # dist/web (test page) and dist/phone/note-editor.html; fails on a file over the later-chunk budget
pnpm --filter @cadenza/note-editor e2e     # browser tests, desktop and phone size; build first
```

## Traps

- The text is never normalised: `\r`, tabs, trailing spaces and a missing last
  newline all come back as they went in. A new feature that rewrites text
  breaks the byte tests. Only text that is pasted, dropped or put in gets "\n"
  as its line end.
- While a keyboard composes a word, change nothing around it: no new look, no
  version. Chrome on Android reports the end of a word on the element's
  `editContext`, not as a DOM event; `live.ts` listens to both.
- Outside insert mode Vim takes no text from a keyboard (`vim.ts`). Keep it:
  a composing keyboard would write into the page past the commands.
- A read-only page takes changes only from `applyVersion`. Commands that
  dispatch on their own are stopped by the filter in `editor.ts`, not by each
  command.
- A web build must use `editorChunkGroups()`: left to itself the bundler puts
  CodeMirror in one file over the budget, or splits it into files that import
  each other in a loop.
- Words come from `@cadenza/strings/noteEditor`, never from `S`: the phone page would hold every screen's words and
  be stale after each change to one. `words.test.ts` checks it.
- The phone page has no network and may load nothing: every byte is in the one
  file, and pictures come only as addresses the app hands in.
- The phone page's count of changes never starts again, also not when another
  note is opened: that is what keeps a late version of one note out of the next.
- Layout can't be read inside a scroll handler: `coordsAtPos` throws there. Ask
  for it with `requestMeasure`, as `tables.ts` does.
- No margin above or below a line or a block of its own: the editor doesn't measure it, and a press further down puts
  the caret too low. Room goes inside, as padding or around an inner element (`Picture` in `widgets.ts`).
- No block wrappers around lines: CodeMirror 6.44.3 loses the line ends after
  one when somebody types beside it. The table tests in `text.spec.ts` show it.
- Chrome on Android types into its own copy of the text (EditContext), which
  `setState` doesn't update: `setText` changes the text first. It also drops a
  Return that has more keys a few milliseconds after it, so browser tests wait
  for the new line before they type on.
- Chrome on Android turns Ctrl+Enter into Enter, so the tick key is a desktop
  key; phones tick by touch or through `toggleTick()`.
