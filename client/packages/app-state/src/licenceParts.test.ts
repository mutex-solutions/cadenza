import { describe, expect, it } from "vitest";
import { licenceParts } from "./licenceParts.ts";

const RULE = "=".repeat(80);
const NOTE = "This file is generated: go run ./cmd/cadenza-check notices -update";

describe("licenceParts", () => {
  it("joins the lines of a paragraph, and keeps headings, lists and who holds the copyright on lines of their own", () => {
    const text = [
      "Third-party software",
      "",
      "npm a@1",
      "    MIT, https://a.test",
      "",
      RULE,
      "npm a@1 (LICENSE)",
      "npm b@2 (LICENSE)",
      "",
      "MIT License",
      "",
      "Copyright (c) 2010 Somebody with quite a long name and an address (a@b.test)",
      "Copyright (c) 2014 Somebody else",
      "",
      "Permission is hereby granted, free of charge, to any person obtaining a copy",
      "of this software, provided that the following conditions are",
      "met:",
      "",
      "   * Redistributions of source code must retain the above copyright",
      "notice and this list.",
      "   * Neither the name of anybody nor the names of its contributors may",
      "be used.",
      "",
      RULE,
      NOTE,
      "",
    ].join("\n");
    expect(licenceParts(text)).toEqual([
      "Third-party software\n\nnpm a@1\n    MIT, https://a.test",
      [
        "npm a@1 (LICENSE)\nnpm b@2 (LICENSE)",
        "MIT License",
        "Copyright (c) 2010 Somebody with quite a long name and an address (a@b.test)\nCopyright (c) 2014 Somebody else",
        "Permission is hereby granted, free of charge, to any person obtaining a copy of this software, provided that the following conditions are met:",
        "* Redistributions of source code must retain the above copyright notice and this list.\n* Neither the name of anybody nor the names of its contributors may be used.",
      ].join("\n\n"),
    ]);
  });
});
