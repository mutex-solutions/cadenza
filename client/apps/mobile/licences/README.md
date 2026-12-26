# The licences the phone app shows

Settings → Open-source licences shows `assets/licences.txt`: everything of others that is in the Android or the iPhone app,
with its licence. `make notices` writes it from the installed packages and the lists here. Build tools are not in it.

| File | What it says | Who writes it |
|---|---|---|
| `code.txt` | The npm packages in the app's code, for both apps | `node apps/mobile/licences/update.mjs` in `client/` |
| `android.txt` | The libraries Gradle puts into the Android app, and the licence each names | `android-parts.gradle` (below) |
| `native.json`, `texts/` | What no package manager says: libraries built into others, the iPhone's pods, licences other than Apache's | by hand |

Fonts and icons copied into the app are named in `cmd/cadenza-check/notices_phone.go`.

npm packages with native code need no list: `linked.mjs` asks Expo which ones a build links, and which pods they need.

## When CI fails

- **"The app shows no licence for …"** while the app's code is built, or "names …, which is not installed": run
  `update.mjs`, then `make notices`.
- **`android.txt` changed:** make the change CI prints, or write the file with the Android SDK, in `client/apps/mobile`:
  `npx expo prebuild --platform android --no-install`, then in `android/`
  `./gradlew --init-script ../licences/android-parts.gradle :app:licenceParts`. Then `make notices`.
- **"native.json does not know / does not name …":** look at the licence in the library's own repository, at the version we
  use. Put its text in `texts/` and an entry in `native.json`. Don't write a copyright line from memory.

A package published without its licence takes the text of another package from the same repository. If there is none,
`make notices` stops and names it.
