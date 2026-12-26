import { expect, it } from "vitest";
import { countFiles, fileIds, filesText, hasFilesOf, isVideoFile, keptFiles, keptOf, refsOf } from "./keptFiles.ts";

const ref = (sha256: string, name = "a.png") => ({ sha256, name, size: 3, type: "image/png" });
const up = { id: "1", name: "a.png", size: 3, type: "image/png", ref: ref("aa") };
const waiting = { id: "2", name: "b.pdf", size: 5, type: "application/pdf" };

it("reads the files kept with words back, and nothing from words that have none or can't be read", () => {
  expect(keptFiles(filesText([up, waiting]))).toEqual([up, waiting]);
  expect(filesText([])).toBeUndefined();
  for (const text of [undefined, null, "", "{", "{}", '[{"id":1}]', '[null,{"id":"1","name":"a","size":1,"type":"x","ref":{}}]'])
    expect(keptFiles(text)).toEqual([]);
});

it("sends only the files the server has", () => {
  expect(refsOf({ files: filesText([up, waiting]) })).toEqual([ref("aa")]);
});

it("keeps files the server has with words again, two of the same bytes apart", () => {
  const files = keptOf([ref("aa"), ref("aa", "copy.png")]);
  expect(refsOf({ files })).toEqual([ref("aa"), ref("aa", "copy.png")]);
  expect(new Set(fileIds({ files }).split(",")).size).toBe(2);
  expect(keptOf(undefined)).toBeUndefined();
});

it("knows whether a reply has the files of some words", () => {
  const words = { files: filesText([up]) };
  expect(hasFilesOf(words, { files: [ref("aa")] })).toBe(true);
  expect(hasFilesOf(words, { files: [ref("bb")] })).toBe(false);
  expect(hasFilesOf(words, {})).toBe(false);
  expect(hasFilesOf({ files: filesText([up, waiting]) }, { files: [ref("aa")] })).toBe(false);
  expect(hasFilesOf({}, { files: [ref("aa")] })).toBe(true);
  // One that never came up was never sent, whatever the reply has.
  expect(hasFilesOf({ files: filesText([waiting]) }, {})).toBe(false);
  // Two of the same bytes are two files, and each has its name.
  const two = { files: keptOf([ref("aa"), ref("aa", "copy.png")]) };
  expect(hasFilesOf(two, { files: [ref("aa", "copy.png"), ref("aa")] })).toBe(true);
  expect(hasFilesOf(two, { files: [ref("aa")] })).toBe(false);
  expect(hasFilesOf(words, { files: [ref("aa", "other.png")] })).toBe(false);
});

it("counts files, and knows a video by its type or its name", () => {
  expect([countFiles(1), countFiles(3)]).toEqual(["1 file", "3 files"]);
  expect(isVideoFile({ name: "a", type: "video/mp4" })).toBe(true);
  expect(isVideoFile({ name: "a.MOV", type: "application/octet-stream" })).toBe(true);
  expect(isVideoFile({ name: "a.pdf", type: "application/pdf" })).toBe(false);
});
