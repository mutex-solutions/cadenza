import { expect, it } from "vitest";
import { fileOrigins, sawFileLink } from "./fileOrigins";
import { hostCsp } from "./hostPolicy";

const pictures = (serverUrl: string) =>
  hostCsp({ serverUrl, nonce: "n", fileOrigins: fileOrigins(serverUrl) })
    .split("; ")
    .find((rule) => rule.startsWith("img-src"));

it("draws pictures from a store without https for a server that is reached without it too", () => {
  sawFileLink("http://192.168.1.5:7380", "http://192.168.1.5:9000/blobs/a?sig=1");
  expect(pictures("http://192.168.1.5:7380")).toBe("img-src 'self' data: blob: http://192.168.1.5:9000");
});

it("draws none from a store without https for a server that has it", () => {
  sawFileLink("https://safe.example", "http://192.168.1.5:9000/blobs/a?sig=1");
  expect(pictures("https://safe.example")).toBe("img-src 'self' data: blob:");
  sawFileLink("https://safe.example", "https://files.example/a");
  expect(pictures("https://safe.example")).toBe("img-src 'self' data: blob: https://files.example");
});

it("takes no kept copy or other scheme for a place", () => {
  sawFileLink("http://10.0.0.2:7380", "data:image/webp;base64,AAAA");
  sawFileLink("http://10.0.0.2:7380", "cadenza-kept:f-a");
  expect(fileOrigins("http://10.0.0.2:7380")).toEqual([]);
});
