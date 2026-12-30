# apps/mobile (@cadenza/mobile)

The phone app (Expo, Android and iOS, phones to tablets). Building and
signing are in `README.md`.

## Map

- `index.ts`, `App.tsx`: entry. `src/app/`: the shell, sources and their
  connections, incoming shares and links.
- `src/features/<feature>/`: library, artifact, settings, sources (sign-in,
  device approval), upload, links, shared (a copy someone sent you).
  `features/artifact/` holds `PostWebView` (the viewer in a WebView),
  `useFullScreen` (a web page over the whole window), `reply/` (the reply
  sheet) and `questions/` (what an agent asks: the bar, the cards at the top,
  the list, the sheet to write in). A question at a part of the post is drawn
  by the page (`src/lib/hostQuestions.ts`) from the same description
  (`src/lib/questionCard.ts`).
- `src/features/note/`: the note page (a canvas that saves itself): `NoteScreen`, the editor of
  `@cadenza/note-editor` in a WebView (`NoteEditorView`; its page is the built file `assets/note/editor.html`), toolbar,
  strips and sheets. `features/canvas/CanvasPage` shows it for a source with the feature "notes" and for a note of
  this phone only; an older source keeps `CanvasScreen` with drafts and Publish.
- `src/lib/notes/`: the rules behind it, plain TypeScript: note files (`store`), one open note (`session`: phone
  first, then the source), the link to the editor's page, moving to a source, sending what waited (`outbox`),
  library rows.
- `src/ui/`: small primitives, one per file (Button, Field, Sheet, Toast, …).
- `src/lib/`: plain TypeScript with no React Native import (WebView bridge,
  layout and fold rules, LAN discovery rules, source storage, push routing).
- `src/native/`: thin wrappers over Expo modules, mocked in tests.
- `modules/cadenza-fold`, `modules/cadenza-discovery`, `modules/cadenza-share`, `modules/cadenza-keyboard`,
  `modules/cadenza-sideways`:
  local native modules (foldable hinge; UDP multicast server discovery; what
  Android apps share into Cadenza; the keyboard for a new note;
  who gets a finger that moves sideways); `plugins/`: config plugins.
- `metro.config.js`, `metro/`: how the app's one file of code is put together. `leaveOut.js` leaves out library code the
  app never runs (each rule has a test against the installed library). Expo's web streams are left out too: read whole
  answers (`text`, `json`, `blob`, `arrayBuffer`), never `res.body` or `res.clone()`; a build with a new use stops.
- `licences/`: what of others is in the app, for the page Settings → About → Open-source licences (`assets/licences.txt`, generated).
  After a change of dependencies see [its README](licences/README.md). `metro/licences.js` stops a build of the app's code
  with a package the page doesn't name.
- `metro/lazyNativeViews.js`: React Native's `UIManager` asked the phone for every native view as the app started. A build
  stops when React Native changes that file: see if it is still needed.
- `index.ts` imports `src/app/readAhead.ts` before the app: the sources are asked for while the app's code still loads.
- `metro/directImports.js`: points imports of `@cadenza/app-state` at the files that hold the names while the app is
  built. Source files keep importing from the package.
- `metro/fixedExports.js`: Expo drops unused exports in releases, then writes plain values where a getter isn't needed.
  Never turn off live bindings globally: Expo's File, Directory and Paths import each other. Check Android and iOS
  exports after upgrading Expo, as its tree shaking and the two serializer steps are experimental.
- `metro/functionNames.js`: functions keep no names in the app's code, so nothing may read a function's or a class's
  `name`. `metro/function-names.gradle` tells Gradle the same: pass it to every release build with
  `--init-script`. It stays out of `plugins/`, so the native project is the same and updates over the air still fit.
  `README.md` says how to read an error.
  A second flag keeps Hermes from copying small functions into every place that calls them (114 KB).
- `metro/unusedNames.js`: the names of React Native that nothing in the app uses, taken out of a release. A build that uses
  one stops and names the file: take it off the list.
- `metro/latePatterns.js`: a pattern with Unicode classes (`/\p{L}/u`) is up to 13 KB of tables in the app's code. In a release
  one inside a function is made when it is first needed, so write such a pattern in a function, not at the top of a file.
- `metro/statePairs.js`: `const [a, setA] = useState()` becomes two reads by place in a release (`useState`, `useReducer` and
  `useTransition` imported from React): 28 KB less. Write it as always.
- `metro/shortModules.js`: in a release `require(_dependencyMap[2])` has the module's number instead, and the mark of a file with
  exports is short: 59 KB less. Don't list a whole module (`Object.keys(x)` after `import * as x`): the mark is among the names.
  `metro/wholeModules.js` stops a build that does, with the file and the line.
- `metro/pageScripts.js`: the scripts in `src/lib/host*.ts` lose their comments and indents in a release.
- `assets/fonts/`: Geist Mono (regular, bold; SIL OFL), embedded by the
  expo-font plugin in `app.json` as the family `MONO` names on both platforms.

## Commands (from `client/`)

```sh
pnpm --filter @cadenza/mobile test        # Vitest for *.test.ts, then jest-expo for *.test.tsx
pnpm --filter @cadenza/mobile typecheck
pnpm --filter @cadenza/mobile android     # needs the Android SDK
pnpm --filter @cadenza/mobile editor-page # after a change to packages/note-editor: writes assets/note/editor.html
```

## Traps

- The note editor's page is committed as `assets/note/editor.html`, a file and not a module: the app's own code has a
  size budget. After a change to `packages/note-editor` run `editor-page` and commit it; `editor-page:check` fails
  when it is stale. `src/native/editorPage.ts` reads it.
- In a component test the editor's page is `src/test/notePage.tsx` (mock `native/editorPage` and `native/fontFiles`), note files and remembered choices are
  `src/test/noteMocks.ts`, and the server is `@cadenza/app-state/test/notes`.
- `*.test.ts` run in Node (Vitest) and must not import react-native;
  component tests are `*.test.tsx` (Jest, React Native Testing Library).
- To fake the server in a component test, mock `@cadenza/app-transport`'s
  `createClient` (see `src/test/source.tsx`); spread `jest.requireActual`.
- Shared rules (filters, rows, links, sign-in) come from `@cadenza/app-state`;
  never copy web logic here.
- The viewer's WebView is as tall as its content, so `vh` in it follows the
  content it sizes. Sizes there come from `--cz-screen` (`src/lib/hostHtml.ts`);
  `client/e2e/src/ui/phone-viewer.spec.ts` checks the layout in Chromium.
- Shares come from `modules/cadenza-share` on Android and `expo-share-intent`
  on iOS (`src/native/sharedIn.ts`). The library's Android code is not linked
  (`expo.autolinking` in `package.json`); its config plugin still adds the
  intent filters on Android and the share extension on iOS.
  The copies they make are deleted by `src/native/sharedFiles.ts`: whoever still reads one after the upload sheet is
  closed must `hold` it.
- `android/` and `ios/` are generated by `expo prebuild` and not committed.
- An svg takes no `transform` and no presses: the code for them is not in the app (`src/lib/svgUse.test.ts`). Draw the
  shape where it belongs, and put a Pressable around it.
- LAN discovery (`modules/cadenza-discovery`) cannot be tested on most
  emulators: multicast needs a real phone on the same Wi-Fi as the server.
  iOS prompts for local network access on first use
  (`NSLocalNetworkUsageDescription` in `app.json`) and requires Apple's
  `com.apple.developer.networking.multicast` entitlement for signed builds;
  Android needs the Wi-Fi multicast and network-state permissions in
  `app.json`, plus future local-network permission support noted in the
  module README.
