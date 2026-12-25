// The app's font files as bytes, for the note editor's page: a WebView can't use the fonts the app itself draws with.
import { Asset } from "expo-asset";
import { File } from "expo-file-system";

/* eslint-disable @typescript-eslint/no-require-imports -- the bundler takes font files only through require */
const FILES: Record<string, { 400: number; 700: number }> = {
  "Atkinson Hyperlegible Next": {
    400: require("../../assets/fonts/AtkinsonHyperlegibleNext_400Regular.ttf"),
    700: require("../../assets/fonts/AtkinsonHyperlegibleNext_700Bold.ttf"),
  },
  "Fira Code": { 400: require("../../assets/fonts/FiraCode_400Regular.ttf"), 700: require("../../assets/fonts/FiraCode_700Bold.ttf") },
  "Fira Sans": { 400: require("../../assets/fonts/FiraSans_400Regular.ttf"), 700: require("../../assets/fonts/FiraSans_700Bold.ttf") },
  Geist: { 400: require("../../assets/fonts/Geist_400Regular.ttf"), 700: require("../../assets/fonts/Geist_700Bold.ttf") },
  "Geist Mono": { 400: require("../../assets/fonts/GeistMono_400Regular.ttf"), 700: require("../../assets/fonts/GeistMono_700Bold.ttf") },
  "IBM Plex Mono": {
    400: require("../../assets/fonts/IBMPlexMono_400Regular.ttf"),
    700: require("../../assets/fonts/IBMPlexMono_700Bold.ttf"),
  },
  "IBM Plex Sans": {
    400: require("../../assets/fonts/IBMPlexSans_400Regular.ttf"),
    700: require("../../assets/fonts/IBMPlexSans_700Bold.ttf"),
  },
  "Instrument Sans": {
    400: require("../../assets/fonts/InstrumentSans_400Regular.ttf"),
    700: require("../../assets/fonts/InstrumentSans_700Bold.ttf"),
  },
  "JetBrains Mono": {
    400: require("../../assets/fonts/JetBrainsMono_400Regular.ttf"),
    700: require("../../assets/fonts/JetBrainsMono_700Bold.ttf"),
  },
  Manrope: { 400: require("../../assets/fonts/Manrope_400Regular.ttf"), 700: require("../../assets/fonts/Manrope_700Bold.ttf") },
  "Plus Jakarta Sans": {
    400: require("../../assets/fonts/PlusJakartaSans_400Regular.ttf"),
    700: require("../../assets/fonts/PlusJakartaSans_700Bold.ttf"),
  },
  "Spline Sans Mono": {
    400: require("../../assets/fonts/SplineSansMono_400Regular.ttf"),
    700: require("../../assets/fonts/SplineSansMono_700Bold.ttf"),
  },
};
/* eslint-enable @typescript-eslint/no-require-imports -- the table of files is over */

export interface FontFile {
  family: string;
  weight: 400 | 700;
  /** The TrueType file in base64. */
  data: string;
}

const read = new Map<string, Promise<FontFile | undefined>>();

async function load(family: string, weight: 400 | 700): Promise<FontFile | undefined> {
  const module = FILES[family]?.[weight];
  if (module === undefined) return undefined;
  const asset = await Asset.fromModule(module).downloadAsync();
  const uri = asset.localUri ?? asset.uri;
  return { family, weight, data: await new File(uri).base64() };
}

/** The regular and bold files of the families, each read once. A file that can't be read is left out. */
export async function fontFiles(families: readonly string[]): Promise<FontFile[]> {
  const wanted = [...new Set(families)].flatMap((family) => ([400, 700] as const).map((weight) => ({ family, weight })));
  const got = await Promise.all(
    wanted.map(({ family, weight }) => {
      const key = `${family}/${weight}`;
      let p = read.get(key);
      if (!p) read.set(key, (p = load(family, weight).catch(() => undefined)));
      return p;
    }),
  );
  return got.filter((f): f is FontFile => !!f);
}
