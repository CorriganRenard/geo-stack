import type { Extent } from "ol/extent";
import Feature from "ol/Feature";
import { fromExtent } from "ol/geom/Polygon";
import type Map from "ol/Map";
import VectorLayer from "ol/layer/Vector";
import WebGLTileLayer from "ol/layer/WebGLTile";
import VectorTileLayer from "ol/layer/VectorTile";
import { transformExtent } from "ol/proj";
import VectorSource from "ol/source/Vector";
import CircleStyle from "ol/style/Circle";
import Fill from "ol/style/Fill";
import Stroke from "ol/style/Stroke";
import Style from "ol/style/Style";
import { PMTilesRasterSource, PMTilesVectorSource } from "ol-pmtiles";
import { PMTiles, TileType } from "pmtiles";

const vectorStyle = new Style({
  stroke: new Stroke({ color: "#1f4b99", width: 1.5 }),
  fill: new Fill({ color: "rgba(31, 75, 153, 0.35)" }),
  image: new CircleStyle({
    radius: 4,
    fill: new Fill({ color: "#1f4b99" }),
  }),
});

const boundsStyle = new Style({
  stroke: new Stroke({ color: "#1f4b99", width: 2 }),
  fill: new Fill({ color: "rgba(31, 75, 153, 0.2)" }),
});

export async function framePMTiles(map: Map, url: string): Promise<void> {
  frameExtent(map, await archiveExtent(map, url));
}

export async function addPMTiles(map: Map, url: string): Promise<string> {
  const header = await new PMTiles(url).getHeader();
  const extent = extentFromHeader(map, header);

  if (header.tileType === TileType.Mvt) {
    map.addLayer(
      new VectorTileLayer({
        source: new PMTilesVectorSource({
          url,
          attributions: "Published layer",
        }),
        style: vectorStyle,
      }),
    );
  } else {
    map.addLayer(
      new WebGLTileLayer({
        source: new PMTilesRasterSource({
          url,
          attributions: "Published layer",
          tileSize: [512, 512],
        }),
      }),
    );
  }

  map.addLayer(
    new VectorLayer({
      source: new VectorSource({
        features: [new Feature(fromExtent(extent))],
      }),
      style: boundsStyle,
    }),
  );
  frameExtent(map, extent);
  return `PMTiles z${header.minZoom}–${header.maxZoom}`;
}

async function archiveExtent(map: Map, url: string): Promise<Extent> {
  return extentFromHeader(map, await new PMTiles(url).getHeader());
}

function extentFromHeader(
  map: Map,
  header: { minLon: number; minLat: number; maxLon: number; maxLat: number },
): Extent {
  return transformExtent(
    [header.minLon, header.minLat, header.maxLon, header.maxLat],
    "EPSG:4326",
    map.getView().getProjection(),
  );
}

function frameExtent(map: Map, extent: Extent): void {
  map.getView().fit(extent, {
    padding: [64, 64, 64, 64],
    maxZoom: 16,
    duration: 400,
  });
}
