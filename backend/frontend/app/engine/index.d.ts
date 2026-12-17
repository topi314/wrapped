export const W: number;
export const H: number;

// Ref is the id of an uploaded picture or song, null without one.
export type Ref = string | null;

export interface Theme {
  design: string;
  preset: string;
  font: string;
  transition: string;
  pictures: string;
  logo: string;
  element: string;
  [key: string]: string | boolean;
}

export interface Block {
  id: string;
  type: "text" | "image" | "emoji" | "shape";
  // The middle and the size, as shares of the content area.
  x: number;
  y: number;
  w: number;
  h: number;
  rotate?: number;
  opacity?: number;
  text?: string;
  size?: number;
  align?: "left" | "center" | "right";
  // A color of the theme or a hex color.
  color?: string;
  surface?: string;
  image?: Ref;
  round?: boolean;
  shape?: string;
  enter?: string;
  delay?: number;
}

// What is in a slide depends on its layout, see layouts.js.
export type SlideData = Record<string, any>;

export interface Slide {
  id: string;
  layout: string;
  hidden: boolean;
  seconds: number | null;
  transition: string;
  photo: Ref;
  data: SlideData;
}

export interface ProjectMusic {
  source: "track" | "custom" | "none";
  track: string;
  asset: Ref;
  name: string;
  start: number;
}

export interface Project {
  version: number;
  title: string;
  language: string;
  seconds: number;
  transitionSpeed: number;
  seed: number;
  theme: Theme;
  music: ProjectMusic;
  slides: Slide[];
}

export interface Entry {
  key: string;
  project: Project;
  changedAt: number;
  thumb?: string;
  // base is the server's version as this browser last saw it, for merging changes made elsewhere.
  online?: { id: string; token: string; version: number; publishedAt: string | null; assets: string[]; base?: Project };
  dirty?: boolean;
  unpublished?: boolean;
}

export interface Column {
  key: string;
  label: string;
  type?: "image";
  max?: number;
  wide?: boolean;
  when?: (data: SlideData) => boolean;
}

export interface Field {
  key: string;
  type: "text" | "textarea" | "image" | "images" | "select" | "toggle" | "range" | "rows" | "blocks";
  label: string;
  max?: number;
  min?: number;
  step?: number;
  lines?: number;
  hint?: string;
  placeholder?: string;
  options?: Record<string, string>;
  columns?: Column[];
  when?: (data: SlideData) => boolean;
}

export interface Layout {
  label: string;
  icon: string;
  help: string;
  fields: Field[];
  defaults: () => SlideData;
}

export interface SlideSpec {
  id: string;
  kind: string;
  seconds: number;
  [key: string]: unknown;
}

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

export class Renderer {
  constructor(canvas: HTMLCanvasElement, options: { resolveImage: (ref: string) => string | null; onImageLoad?: () => void });
  canvas: HTMLCanvasElement;
  slides: SlideSpec[];
  readonly duration: number;
  setSlides(slides: SlideSpec[], theme: Theme, transitionSpeed?: number, seed?: number): void;
  slideAt(time: number): { index: number; local: number };
  startOf(index: number): number;
  secondsOf(index: number): number;
  stillOf(index: number): number;
  transitionName(index: number): string;
  drawFrame(time: number): void;
  preload(): Promise<void>;
  refresh(): void;
}

export class Music {
  start: number;
  buffer: AudioBuffer | null;
  readonly position: number;
  load(key: string | null, source: string | Blob | null): Promise<void>;
  play(offset: number, duration: number): void;
  endIn(seconds: number): void;
  stop(): void;
  close(): void;
  setVolume(volume: number): void;
}

export interface ExportOptions {
  format?: string;
  signal?: AbortSignal;
  onStart?: (realTime: boolean) => void;
  onProgress?: (progress: number) => void;
  onFinishing?: () => void;
}

export interface IconColors {
  main: number;
  second: number | null;
  brightness: number;
  chroma: number;
}

export interface DesignInfo {
  label: string;
  font: string;
  fixedFont?: boolean;
  presets: Record<string, { label: string; [key: string]: string | boolean }>;
  toggles: string[];
}

export const BLOCK_SHAPES: Record<string, string>;
export const BLOCK_ENTERS: Record<string, string>;
export function contentBox(renderer: Renderer): Box;
export const DESIGN_INFO: Record<string, DesignInfo>;
export function swatchColors(design: string, theme: Theme): string[];
export function download(blob: Blob, name: string): void;
export function exportStatus(realTime: boolean): string;
export function exportVideo(renderer: Renderer, music: Music, options?: ExportOptions): Promise<{ blob: Blob; ext: string } | null>;
export function usableFormats(canvas: HTMLCanvasElement): Promise<{ value: string; label: string }[]>;
export function videoName(title: string): string;
export function iconColors(url: string): Promise<IconColors | null>;
export function iconTheme(theme: Theme, colors: IconColors): Theme;
export const LANGUAGES: Record<string, { label: string }>;
export function loadLanguage(code: string): Promise<boolean>;
export const HEADER_PHOTO: string[];
export const LAYOUTS: Record<string, Layout>;
export function slideName(slide: Slide): string;
export function randomColors(theme: Theme): Theme;
export function randomTheme(theme: Theme): Theme;
export function trackFor(design: string): string;
export function buildSlides(project: Project): SlideSpec[];
export function addPhoto(file: Blob): Promise<string>;
export function addSong(file: Blob): Promise<string>;
export function cleanAssets(): Promise<void>;
export function defaultProject(): Project;
export function deleteEntry(key: string): Promise<void>;
export function exportFile(project: Project): Promise<Blob>;
export function getAsset(id: string): Promise<Blob | undefined>;
export function importFile(file: Blob): Promise<Project>;
export function isAsset(ref: unknown): ref is string;
export function listEntries(): Promise<Entry[]>;
export function loadEntry(key: string): Promise<Entry | undefined>;
export function makeSlide(layout: string, data?: SlideData): Slide;
export const MAX_SLIDES: number;
export function newSlideID(): string;
export function normalizeProject(project: unknown): Project;
export function projectAssets(project: Project): string[];
export function putAsset(id: string, blob: Blob): Promise<void>;
export function saveEntry(entry: Entry): Promise<void>;
export function chosenLook(theme: Theme): { transition: string; pictures: string; logo: string };
export function lookFor(design: string, theme: Theme): { transition: string; pictures: string; logo: string };
export const COLOR_KEYS: [string, string][];
export const FONTS: Record<string, { label: string }>;
export function loadFont(key: string): Promise<boolean>;
export function presetTheme(design?: string, preset?: string): Theme;
export const TOGGLE_KEYS: [string, string][];
export const TRACKS: Record<string, string>;
export const TRANSITION_CHOICES: [string, [string, string][]][];
export function isMix(name: string): boolean;
export function newSeed(): number;
