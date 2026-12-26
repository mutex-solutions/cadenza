import { Asset } from "expo-asset";
import { File } from "expo-file-system";

/** The text of a file of the app, named by its require: it is on the phone, so this needs no network. */
export async function assetText(file: number): Promise<string> {
  const asset = await Asset.fromModule(file).downloadAsync();
  return new File(asset.localUri ?? asset.uri).text();
}
