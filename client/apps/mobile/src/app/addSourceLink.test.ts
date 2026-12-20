import { describe, expect, it } from "vitest";
import { addSourceUrl } from "./addSourceLink";

describe("addSourceUrl", () => {
  it("reads the server address a QR code carries", () => {
    expect(addSourceUrl("cadenza://add-source?url=http%3A%2F%2F192.168.1.20%3A24411")).toBe("http://192.168.1.20:24411");
  });
  it("ignores other links and odd addresses", () => {
    expect(addSourceUrl("cadenza://open?url=https%3A%2F%2Fx.example%2Fa%2Ft_1")).toBeNull();
    expect(addSourceUrl("cadenza://add-source?url=javascript%3Aalert(1)")).toBeNull();
    expect(addSourceUrl("cadenza://add-source?url=http%3A%2F%2Fu%3Ap%40h.example")).toBeNull();
    expect(addSourceUrl("cadenza://add-source")).toBeNull();
  });
});
