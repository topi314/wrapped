// Writes what the layouts, designs and transitions of the engine are to backend/catalog.json, for the Go backend. Its MCP
// server tells AIs from it what they can use, and checks what they send against it. Run it after changing the engine:
// npm run catalog. The workflow fails when the file is out of date.

import {writeFile} from "node:fs/promises";
import {BLOCK_ENTERS, BLOCK_SHAPES} from "../app/engine/extra.js";
import {DEFAULT_DESIGN, DESIGN_INFO} from "../app/engine/designs/palettes.js";
import {LANGUAGES} from "../app/engine/i18n.js";
import {HEADER_PHOTO, LAYOUTS} from "../app/engine/layouts.js";
import {BLOCK_TYPES, MAX_SLIDES} from "../app/engine/store.js";
import {COLOR_KEYS, FONTS, presetTheme, TOGGLE_KEYS} from "../app/engine/themes.js";
import {STANDARD_TRACK, TRACKS} from "../app/engine/tracks.js";
import {TRANSITION_CHOICES} from "../app/engine/transitions.js";

// Only these have defaults that aren't content: what a new slide shows as an example is left out.
const SETTINGS = ["toggle", "select", "range"];

const field = ({key, type, label, max, min, step, hint, placeholder, options, columns}) => ({
    key, type, label, max, min, step, hint, placeholder, options,
    columns: columns?.map(({key, label, type = "text", max}) => ({key, label, type, max})),
});

const catalog = {
    maxSlides: MAX_SLIDES,
    headerPhoto: HEADER_PHOTO,
    layouts: Object.entries(LAYOUTS).map(([key, layout]) => {
        const defaults = layout.defaults();
        return {
            key, label: layout.label, help: layout.help,
            fields: layout.fields.map(field),
            defaults: Object.fromEntries(layout.fields.filter((f) => SETTINGS.includes(f.type)).map((f) => [f.key, defaults[f.key]])),
        };
    }),
    defaultDesign: DEFAULT_DESIGN,
    designs: Object.entries(DESIGN_INFO).map(([key, info]) => ({
        key, label: info.label, fixedFont: !!info.fixedFont, toggles: info.toggles || [], elements: !!info.elements,
        presets: Object.entries(info.presets).map(([preset, {label}]) => ({key: preset, label, theme: presetTheme(key, preset)})),
    })),
    fonts: Object.fromEntries(Object.entries(FONTS).map(([key, {label}]) => [key, label])),
    colorKeys: Object.fromEntries(COLOR_KEYS),
    toggleKeys: Object.fromEntries(TOGGLE_KEYS),
    transitions: TRANSITION_CHOICES.map(([group, choices]) => ({group: group || "Mixes and more", choices: Object.fromEntries(choices)})),
    tracks: TRACKS,
    standardTrack: STANDARD_TRACK,
    languages: Object.fromEntries(Object.entries(LANGUAGES).map(([code, {label}]) => [code, label])),
    blocks: {types: BLOCK_TYPES, shapes: BLOCK_SHAPES, enters: BLOCK_ENTERS},
};

await writeFile(new URL("../../backend/catalog.json", import.meta.url), JSON.stringify(catalog, null, 2) + "\n");
