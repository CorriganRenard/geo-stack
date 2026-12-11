import type Map from "ol/Map";

export function archiveKind(url: string): "pmtiles" | "cog" | null {
  const path = pathname(url);
  if (path.endsWith(".pmtiles")) return "pmtiles";
  if (path.endsWith(".tif") || path.endsWith(".tiff")) return "cog";
  return null;
}

function pathname(url: string): string {
  try {
    return new URL(url, "http://localhost").pathname.toLowerCase();
  } catch {
    return url.split("?")[0].toLowerCase();
  }
}

// Adds a published archive and frames it. The map view stays EPSG:3857.
// PMTiles and GeoTIFF code load on demand so the basemap stays small.
export async function frameArchive(map: Map, url: string): Promise<void> {
  const kind = archiveKind(url);
  if (kind === "pmtiles") {
    const { framePMTiles } = await import("./pmtiles-layer");
    await framePMTiles(map, url);
    return;
  }
  if (kind === "cog") {
    const { frameCOG } = await import("./cog-layer");
    await frameCOG(map, url);
    return;
  }
  throw new Error("URL must end in .pmtiles or .tif");
}

export async function addArchive(map: Map, url: string): Promise<string> {
  const kind = archiveKind(url);
  if (kind === "pmtiles") {
    const { addPMTiles } = await import("./pmtiles-layer");
    return addPMTiles(map, url);
  }
  if (kind === "cog") {
    const { addCOG } = await import("./cog-layer");
    return addCOG(map, url);
  }
  throw new Error("URL must end in .pmtiles or .tif");
}
