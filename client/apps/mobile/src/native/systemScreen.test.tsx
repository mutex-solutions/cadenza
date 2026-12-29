import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { Platform } from "react-native";
import * as DocumentPicker from "expo-document-picker";
import { Directory } from "expo-file-system";
import * as ImagePicker from "expo-image-picker";
import * as Sharing from "expo-sharing";
import { modalTurns, SLIDE_MS } from "../lib/modalTurns";
import { pickFiles } from "./files";
import { pickToAttach } from "./photos";
import { openLocalFile, pickFolder, shareFile } from "./shareFile";

jest.unmock("../lib/modalTurns");

const mockPreview = jest.fn(async () => undefined);
const mockNone = async () => ({ canceled: true, assets: [] });
jest.mock("expo-document-picker", () => ({ getDocumentAsync: jest.fn(() => mockNone()) }));
jest.mock("expo-image-picker", () => ({
  requestCameraPermissionsAsync: jest.fn(async () => ({ granted: true })),
  launchCameraAsync: jest.fn(() => mockNone()),
  launchImageLibraryAsync: jest.fn(() => mockNone()),
  UIImagePickerControllerQualityType: { Medium: 1 },
}));
jest.mock("expo-image-manipulator", () => ({ ImageManipulator: {}, SaveFormat: {} }));
jest.mock("expo-sharing", () => ({ shareAsync: jest.fn(async () => undefined) }));
jest.mock("expo-file-system", () => {
  class File {
    preview = mockPreview;
  }
  return { File, Directory: { pickDirectoryAsync: jest.fn(async () => undefined) }, Paths: { cache: { uri: "file:///cache" } } };
});

beforeEach(() => void jest.useFakeTimers());
afterEach(async () => {
  await jest.advanceTimersByTimeAsync(SLIDE_MS);
  jest.useRealTimers();
  jest.restoreAllMocks();
  jest.clearAllMocks();
});

const SCREENS: [string, () => Promise<unknown>, () => unknown][] = [
  ["your files", () => pickFiles(), () => DocumentPicker.getDocumentAsync],
  ["your photos", () => pickToAttach("library"), () => ImagePicker.launchImageLibraryAsync],
  ["the camera", () => pickToAttach("camera"), () => ImagePicker.launchCameraAsync],
  ["the share sheet", () => shareFile("file:///cache/a.pdf", "a.pdf"), () => Sharing.shareAsync],
  ["your folders", () => pickFolder(), () => Directory.pickDirectoryAsync],
  ["a file", () => openLocalFile("file:///cache/a.pdf", "a.pdf", "application/pdf"), () => mockPreview],
];

/** A sheet that is open, such as the one whose button was pressed. */
async function openSheet() {
  const sheet = modalTurns.join({ show: () => undefined, lost: () => undefined, gaveUp: () => undefined });
  sheet.want(true);
  await jest.advanceTimersByTimeAsync(0);
  sheet.shown();
  return sheet;
}

it.each(SCREENS)("opens %s on iOS only when the sheet that closes for it has gone", async (_, open, native) => {
  const sheet = await openSheet();
  const done = open();
  sheet.want(false);
  await jest.advanceTimersByTimeAsync(400);
  expect(native()).not.toHaveBeenCalled();
  sheet.gone();
  await jest.advanceTimersByTimeAsync(0);
  expect(native()).toHaveBeenCalledTimes(1);
  await done;
  sheet.leave();
});

it.each(SCREENS)("opens %s on Android at once", async (_, open, native) => {
  jest.replaceProperty(Platform, "OS", "android");
  const sheet = await openSheet();
  const done = open();
  sheet.want(false);
  // The camera asks first whether it may.
  await jest.advanceTimersByTimeAsync(0);
  expect(native()).toHaveBeenCalledTimes(1);
  await done;
  sheet.gone();
  sheet.leave();
});
