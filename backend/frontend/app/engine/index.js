// What the website uses of the engine. The types are in index.d.ts.

export {BLOCK_ENTERS, BLOCK_SHAPES, contentBox} from "./extra.js";
export {DESIGN_INFO, swatchColors} from "./designs/palettes.js";
export {download, exportStatus, exportVideo, Music, usableFormats, videoName} from "./export.js";
export {iconColors, iconTheme} from "./icon.js";
export {LANGUAGES, loadLanguage} from "./i18n.js";
export {HEADER_PHOTO, LAYOUTS, slideName} from "./layouts.js";
export {randomColors, randomTheme, trackFor} from "./randomize.js";
export {H, Renderer, W} from "./render.js";
export {buildSlides} from "./slides.js";
export {
    addPhoto, addSong, cleanAssets, defaultProject, deleteEntry, exportFile, getAsset, importFile, isAsset, listEntries, loadEntry, makeSlide, MAX_SLIDES,
    newSlideID, normalizeProject, projectAssets, putAsset, saveEntry,
} from "./store.js";
export {chosenLook, COLOR_KEYS, FONTS, loadFont, lookFor, presetTheme, TOGGLE_KEYS} from "./themes.js";
export {TRACKS} from "./tracks.js";
export {isMix, newSeed, TRANSITION_CHOICES} from "./transitions.js";
