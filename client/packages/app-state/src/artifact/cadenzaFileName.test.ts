import { expect, it } from "vitest";
import cases from "../../../../../internal/pkg/titleslug/testdata/names.json";
import { cadenzaFileName } from "./cadenzaFileName.ts";

// The server's test reads the same file, so the name shown is the name saved.
it.each(cases)("names an export like the server: $why", ({ title, name }) => {
  expect(cadenzaFileName(title)).toBe(`${name}.cadenza`);
});
