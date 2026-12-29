import { render, screen } from "@testing-library/react";
import { LoadingBoundary } from "../../app/lazy.ts";
import { expect, it, vi } from "vitest";
import { loadReadingFont } from "../../theme/readingFont.ts";
import { artifactRoutes } from "./routes.tsx";

vi.mock("../../theme/readingFont.ts", () => ({ loadReadingFont: vi.fn() }));
vi.mock("./ArtifactPage.tsx", () => ({ default: ({ id }: { id: string }) => <p>Artifact {id}</p> }));

it("opening an artifact starts loading its reading font with the page's code", async () => {
  const Artifact = artifactRoutes.routes.find((r) => r.name === "artifact")!.component;
  render(
    <LoadingBoundary fallback="Loading">
      <Artifact params={{ id: "a1" }} />
    </LoadingBoundary>,
  );
  expect(screen.getByText("Loading")).toBeTruthy();
  expect(loadReadingFont).toHaveBeenCalledOnce();
  expect(await screen.findByText("Artifact a1")).toBeTruthy();
});
