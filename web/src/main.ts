import Map from "ol/Map";
import View from "ol/View";
import TileLayer from "ol/layer/Tile";
import OSM from "ol/source/OSM";
import { fromLonLat } from "ol/proj";
import "ol/ol.css";
import "./style.css";
import { addArchive, frameArchive } from "./archive";

type Layer = {
  id: string;
  name: string;
  format: string;
  min_zoom: number | null;
  max_zoom: number | null;
};

type Job = {
  id: string;
  filename: string;
  status: string;
  error: string | null;
};

const statusQuery = document.querySelector<HTMLParagraphElement>("#status");
const layerList = document.querySelector<HTMLUListElement>("#layers");
const jobList = document.querySelector<HTMLUListElement>("#jobs");
const uploadForm = document.querySelector<HTMLFormElement>("#upload-form");
const uploadInput = document.querySelector<HTMLInputElement>("#upload-file");

if (!statusQuery || !layerList || !jobList || !uploadForm || !uploadInput) {
  throw new Error("map page is missing its panel");
}
const statusEl: HTMLParagraphElement = statusQuery;
const layersEl: HTMLUListElement = layerList;
const jobsEl: HTMLUListElement = jobList;
const fileInput: HTMLInputElement = uploadInput;

const loaded = new Set<string>();

const map = new Map({
  target: "map",
  layers: [
    new TileLayer({
      source: new OSM(),
    }),
  ],
  view: new View({
    center: fromLonLat([-98.5, 39.8]),
    zoom: 4,
  }),
});

uploadForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const file = fileInput.files?.[0];
  if (!file) return;
  void upload(file);
});

const initial = new URLSearchParams(location.search).get("url");
if (initial) {
  void loadArchive(initial);
}

void refresh();
window.setInterval(() => {
  void refresh();
}, 4000);

async function refresh(): Promise<void> {
  try {
    const [layers, jobs] = await Promise.all([
      getJSON<Layer[]>("/api/layers"),
      getJSON<Job[]>("/api/jobs"),
    ]);
    renderLayers(layers);
    renderJobs(jobs);
  } catch (err) {
    setStatus(messageOf(err), true);
  }
}

function renderLayers(layers: Layer[]): void {
  layersEl.replaceChildren();
  if (layers.length === 0) {
    layersEl.append(item("Nothing published yet."));
    return;
  }
  for (const layer of layers) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "layer";
    button.textContent = `${layer.name} (${layer.format})`;
    button.setAttribute("aria-pressed", loaded.has(layer.id) ? "true" : "false");
    button.addEventListener("click", () => {
      void openLayer(layer);
    });
    const li = document.createElement("li");
    li.append(button);
    layersEl.append(li);
  }
}

function renderJobs(jobs: Job[]): void {
  jobsEl.replaceChildren();
  if (jobs.length === 0) {
    jobsEl.append(item("No jobs yet."));
    return;
  }
  for (const job of jobs) {
    const text = job.error ? `${job.filename} — ${job.status}: ${job.error}` : `${job.filename} — ${job.status}`;
    jobsEl.append(item(text));
  }
}

async function openLayer(layer: Layer): Promise<void> {
  setStatus(`Opening ${layer.name}…`);
  try {
    const access = await getJSON<{ url: string }>(`/api/layers/${layer.id}/access`);
    if (loaded.has(layer.id)) {
      await frameArchive(map, access.url);
    } else {
      await addArchive(map, access.url);
      loaded.add(layer.id);
    }
    setStatus(`Showing ${layer.name}`);
    await refresh();
  } catch (err) {
    setStatus(messageOf(err), true);
  }
}

async function upload(file: File): Promise<void> {
  setStatus("Requesting upload…");
  try {
    const created = await fetch("/api/uploads", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ filename: file.name }),
    });
    if (!created.ok) {
      throw new Error((await created.text()).trim() || `upload failed (${created.status})`);
    }
    const body = (await created.json()) as { upload_url: string };
    setStatus("Uploading…");
    const put = await fetch(body.upload_url, { method: "PUT", body: file });
    if (!put.ok) {
      throw new Error(`upload failed (${put.status})`);
    }
    fileInput.value = "";
    setStatus("Queued for conversion");
    await refresh();
  } catch (err) {
    setStatus(messageOf(err), true);
  }
}

async function loadArchive(url: string): Promise<void> {
  setStatus("Loading…");
  try {
    setStatus(await addArchive(map, url));
  } catch (err) {
    setStatus(messageOf(err), true);
  }
}

async function getJSON<T>(path: string): Promise<T> {
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `${path} failed (${response.status})`);
  }
  return (await response.json()) as T;
}

function item(text: string): HTMLLIElement {
  const li = document.createElement("li");
  li.textContent = text;
  return li;
}

function setStatus(message: string, error = false): void {
  statusEl.textContent = message;
  statusEl.dataset.error = error ? "true" : "false";
}

function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : "Request failed";
}
