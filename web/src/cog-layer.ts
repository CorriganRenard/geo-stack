import type Map from "ol/Map";
import WebGLTileLayer from "ol/layer/WebGLTile";
import GeoTIFF from "ol/source/GeoTIFF";
import { transformExtent } from "ol/proj";

export async function frameCOG(map: Map, url: string): Promise<void> {
  const source = new GeoTIFF({
    sources: [{ url }],
  });
  await fitCOG(map, source);
}

export async function addCOG(map: Map, url: string): Promise<string> {
  const source = new GeoTIFF({
    sources: [{ url }],
  });
  const layer = new WebGLTileLayer({ source });
  map.addLayer(layer);

  try {
    await fitCOG(map, source);
  } catch (err) {
    map.removeLayer(layer);
    throw err instanceof Error ? err : new Error("raster failed to load");
  }
  return "Cloud Optimized GeoTIFF";
}

async function fitCOG(map: Map, source: GeoTIFF): Promise<void> {
  const view = await source.getView();
  if (!view.extent) return;
  const projection = view.projection ?? "EPSG:3857";
  map.getView().fit(transformExtent(view.extent, projection, map.getView().getProjection()), {
    padding: [64, 64, 64, 64],
    maxZoom: 16,
    duration: 400,
  });
}
