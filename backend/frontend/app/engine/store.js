// What this browser remembers: projects, and their pictures and songs. A project only leaves the browser when somebody
// saves it online or exports it as a file.

import {browserLanguage, LANGUAGES} from "./i18n.js";
import {HEADER_PHOTO, LAYOUTS} from "./layouts.js";
import {normalizeTheme, presetTheme} from "./themes.js";
import {STANDARD_TRACK, TRACKS} from "./tracks.js";
import {newSeed} from "./transitions.js";

const DB_NAME = "wrapped";
const DB_VERSION = 1;
const MAX_PHOTO_SIZE = 1440;
const FILE_TYPE = "wrapped-project";

// MAX_SLIDES keeps videos and projects at a size browsers can handle.
export const MAX_SLIDES = 60;

const ASSET = /^(photo|song)-[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

// isAsset reports whether a reference is an uploaded file.
export const isAsset = (ref) => typeof ref === "string" && ASSET.test(ref);

export const newSlideID = () => crypto.randomUUID().slice(0, 8);

// makeSlide returns a new slide. data replaces parts of what the layout starts with.
export function makeSlide(layout, data = {}) {
    return {id: newSlideID(), layout, hidden: false, seconds: null, transition: "", photo: null, data: {...LAYOUTS[layout].defaults(), ...data}};
}

export function defaultProject() {
    return {
        version: 1,
        title: "",
        // The language of the texts that the designs write themselves.
        language: browserLanguage(),
        seconds: 5,
        // How fast one slide changes to the next, 1 is normal.
        transitionSpeed: 1,
        // seed shuffles the order of the transition mixes, every wrapped has its own.
        seed: newSeed(),
        theme: presetTheme(),
        // source is track for a built-in one, custom for an uploaded song or none. start is where in the song it begins.
        music: {source: "track", track: STANDARD_TRACK, asset: null, name: "", start: 0},
        slides: [],
    };
}

const within = (value, low, high, standard) => Math.min(Math.max(Number(value) || standard, low), high);
const COLOR = /^#[0-9a-f]{3}([0-9a-f]{3})?$/i;

// normalizeProject fills in what is missing and drops what this version doesn't know. Projects come from files, links and
// other people, so nothing about them can be taken for granted.
export function normalizeProject(project) {
    const base = defaultProject();
    const p = {...base, ...(project && typeof project === "object" ? project : {})};
    const theme = normalizeTheme(p.theme);
    for (const [key, value] of Object.entries(presetTheme(theme.design))) {
        if (typeof theme[key] !== typeof value || (COLOR.test(value) && !COLOR.test(theme[key]))) {
            theme[key] = value;
        }
    }
    const music = {...base.music, ...(p.music && typeof p.music === "object" ? p.music : {})};
    if (music.source === "custom" ? !isAsset(music.asset) : music.source === "track" ? !TRACKS[music.track] : true) {
        music.source = music.source === "track" ? "track" : "none";
    }
    music.track = TRACKS[music.track] ? music.track : STANDARD_TRACK;
    music.start = Math.max(Number(music.start) || 0, 0);
    const ids = new Set();
    return {
        version: 1,
        title: String(p.title || "").slice(0, 120),
        language: LANGUAGES[p.language] ? p.language : "en",
        seconds: within(p.seconds, 3, 15, 5),
        transitionSpeed: within(p.transitionSpeed, 0.5, 2, 1),
        // Older projects have none, and keep the order they had.
        seed: Number.isInteger(p.seed) && p.seed > 0 ? p.seed : 0,
        theme,
        music,
        slides: (Array.isArray(p.slides) ? p.slides : []).filter((s) => Object.hasOwn(LAYOUTS, s?.layout)).slice(0, MAX_SLIDES).map((s) => {
            const id = typeof s.id === "string" && /^[\w-]{1,40}$/.test(s.id) && !ids.has(s.id) ? s.id : newSlideID();
            ids.add(id);
            return {
                id,
                layout: s.layout,
                hidden: !!s.hidden,
                seconds: s.seconds ? within(s.seconds, 2, 30, 5) : null,
                transition: typeof s.transition === "string" ? s.transition : "",
                photo: HEADER_PHOTO.includes(s.layout) && isAsset(s.photo) ? s.photo : null,
                data: normalizeData(s.layout, s.data),
            };
        }),
    };
}

// The types a block of the free canvas can have.
export const BLOCK_TYPES = ["text", "image", "emoji", "shape"];

function normalizeBlock(block, i) {
    const share = (value, standard) => (Number.isFinite(value) ? Math.min(Math.max(value, -1), 2) : standard);
    return {
        ...block,
        id: String(block.id || i),
        x: share(block.x, 0.5), y: share(block.y, 0.5),
        w: Math.max(share(block.w, 0.5), 0.02), h: Math.max(share(block.h, 0.2), 0.01),
        rotate: Number(block.rotate) || 0,
        image: isAsset(block.image) ? block.image : null,
    };
}

// normalizeData makes sure that every field of a layout has the type its drawing code expects.
function normalizeData(layout, data) {
    const base = LAYOUTS[layout].defaults();
    const given = data && typeof data === "object" ? data : {};
    const result = {};
    const text = (value) => (["string", "number"].includes(typeof value) ? String(value).slice(0, 5000) : "");
    for (const field of LAYOUTS[layout].fields) {
        const value = field.key in given ? given[field.key] : base[field.key];
        switch (field.type) {
            case "toggle":
                result[field.key] = !!value;
                break;
            case "range":
                result[field.key] = within(value, field.min, field.max, value === 0 ? 0 : base[field.key]);
                break;
            case "select":
                result[field.key] = Object.hasOwn(field.options, value) ? value : base[field.key];
                break;
            case "image":
                result[field.key] = isAsset(value) ? value : null;
                break;
            case "images":
                result[field.key] = (Array.isArray(value) ? value : []).filter(isAsset).slice(0, field.max);
                break;
            case "rows":
                result[field.key] = (Array.isArray(value) ? value : []).filter((row) => row && typeof row === "object").slice(0, field.max)
                    .map((row) => Object.fromEntries(field.columns.map((c) => [c.key, c.type === "image" ? (isAsset(row[c.key]) ? row[c.key] : null) : text(row[c.key])])));
                break;
            case "blocks":
                result[field.key] = (Array.isArray(value) ? value : []).filter((b) => BLOCK_TYPES.includes(b?.type)).slice(0, field.max).map(normalizeBlock);
                break;
            default:
                result[field.key] = text(value);
        }
    }
    return result;
}

// projectAssets returns every picture and song a project uses.
export function projectAssets(project) {
    const found = new Set();
    const walk = (value) => {
        if (isAsset(value)) {
            found.add(value);
        } else if (value && typeof value === "object") {
            Object.values(value).forEach(walk);
        }
    };
    walk(project.slides);
    if (project.music.source === "custom") {
        walk(project.music.asset);
    }
    return [...found];
}

let dbPromise;

function db() {
    if (!dbPromise) {
        dbPromise = new Promise((resolve, reject) => {
            const req = indexedDB.open(DB_NAME, DB_VERSION);
            req.onupgradeneeded = () => {
                // entries have a project with what this browser knows about it, see saveEntry.
                req.result.createObjectStore("entries", {keyPath: "key"});
                req.result.createObjectStore("assets");
            };
            req.onsuccess = () => resolve(req.result);
            req.onerror = () => reject(req.error);
        });
        // The next call tries again.
        dbPromise.catch(() => {
            dbPromise = null;
        });
    }
    return dbPromise;
}

async function tx(store, mode, fn) {
    const d = await db();
    return new Promise((resolve, reject) => {
        const t = d.transaction(store, mode);
        const req = fn(t.objectStore(store));
        t.oncomplete = () => resolve(req ? req.result : undefined);
        t.onerror = () => reject(t.error);
        t.onabort = () => reject(t.error);
    });
}

// listEntries returns all projects of this browser, the last changed first.
export async function listEntries() {
    return (await tx("entries", "readonly", (s) => s.getAll())).sort((a, b) => b.changedAt - a.changedAt);
}

export const loadEntry = (key) => tx("entries", "readonly", (s) => s.get(key));

// saveEntry remembers a project:
//
//   key        the id of the project online, or local- and something random
//   project    the project itself
//   changedAt  when it was last changed
//   thumb      a small picture of its first slide, as data URL
//   online     {id, token, version, publishedAt} once it was saved online
//   dirty      it has changes that aren't online yet
//   unpublished  it has changes since it was last published
export const saveEntry = (entry) => tx("entries", "readwrite", (s) => s.put(entry));

export const deleteEntry = (key) => tx("entries", "readwrite", (s) => s.delete(key));

export const getAsset = (id) => tx("assets", "readonly", (s) => s.get(id));

export const putAsset = (id, blob) => tx("assets", "readwrite", (s) => s.put(blob, id));

// cleanAssets deletes the files no project uses anymore. Only call it when nobody is editing, because undo may need them.
export async function cleanAssets() {
    const used = new Set((await listEntries()).flatMap((entry) => projectAssets(normalizeProject(entry.project))));
    for (const id of await tx("assets", "readonly", (s) => s.getAllKeys())) {
        if (!used.has(id)) {
            await tx("assets", "readwrite", (s) => s.delete(id));
        }
    }
}

// addPhoto makes a picture smaller if it is large, stores it and returns its id.
export async function addPhoto(file) {
    const blob = await resizeImage(file);
    const id = "photo-" + crypto.randomUUID();
    await putAsset(id, blob);
    return id;
}

// addSong stores a song and returns its id.
export async function addSong(file) {
    const id = "song-" + crypto.randomUUID();
    await putAsset(id, file);
    return id;
}

async function resizeImage(file) {
    let bitmap;
    try {
        bitmap = await createImageBitmap(file);
    } catch {
        throw new Error(`${file.name || "This file"} is not a picture this browser can open`);
    }
    const scale = Math.min(1, MAX_PHOTO_SIZE / Math.max(bitmap.width, bitmap.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(bitmap.width * scale);
    canvas.height = Math.round(bitmap.height * scale);
    canvas.getContext("2d").drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    bitmap.close();
    // WebP keeps see-through parts. Browsers that can't write it make a PNG instead, which is too large for photos.
    const webp = await new Promise((resolve) => canvas.toBlob(resolve, "image/webp", 0.88));
    if (webp?.type === "image/webp" || isTransparent(canvas)) {
        return webp;
    }
    return new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.88));
}

function isTransparent(canvas) {
    const small = document.createElement("canvas");
    small.width = small.height = 64;
    const ctx = small.getContext("2d");
    ctx.drawImage(canvas, 0, 0, 64, 64);
    const {data} = ctx.getImageData(0, 0, 64, 64);
    return data.some((v, i) => i % 4 === 3 && v < 250);
}

// exportFile returns a project with its pictures and song as one file.
export async function exportFile(project) {
    const assets = {};
    for (const id of projectAssets(project)) {
        const blob = await getAsset(id);
        if (blob) {
            assets[id] = await blobToDataURL(blob);
        }
    }
    return new Blob([JSON.stringify({type: FILE_TYPE, version: 1, project, assets})], {type: "application/json"});
}

// importFile stores the pictures and the song of an exported project and returns the project.
export async function importFile(file) {
    let parsed;
    try {
        parsed = JSON.parse(await file.text());
    } catch {
        throw new Error("This file is not a wrapped");
    }
    if (parsed?.type === "campfire-wrapped") {
        throw new Error("This is a project from Campfire Tools. It needs the numbers of its club, so it only works there.");
    }
    if (parsed?.type !== FILE_TYPE || !parsed.project) {
        throw new Error("This file is not a wrapped");
    }
    for (const [id, url] of Object.entries(parsed.assets || {})) {
        if (isAsset(id) && /^data:(image|audio|video)\/[\w.+-]+;base64,/.test(url)) {
            await putAsset(id, await (await fetch(url)).blob());
        }
    }
    return normalizeProject(parsed.project);
}

function blobToDataURL(blob) {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(reader.result);
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(blob);
    });
}
