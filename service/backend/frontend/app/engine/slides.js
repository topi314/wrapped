// Turns a project into the slides the renderer draws.

import {setLanguage} from "./i18n.js";
import {HEADER_PHOTO, LAYOUTS} from "./layouts.js";

// initialPicture stands in for a picture nobody picked: the first letter on the colors of the theme.
function initialPicture(text, theme) {
    const letter = [...String(text || "").trim().toUpperCase()][0] || "★";
    const escaped = letter.replace(/[<>&"']/g, (c) => `&#${c.charCodeAt(0)};`);
    return "data:image/svg+xml," + encodeURIComponent(
        `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="600"><defs><linearGradient id="g" x2="1" y2="1"><stop stop-color="${theme.blobA}"/><stop offset="1" stop-color="${theme.blobB}"/></linearGradient></defs>`
        + `<rect width="600" height="600" fill="url(#g)"/><text x="300" y="310" font-family="Arial, sans-serif" font-weight="900" font-size="320" fill="#fff" text-anchor="middle" dominant-baseline="central">${escaped}</text></svg>`,
    );
}

// buildSlides returns the slide specs for the slides that aren't hidden. One slide of the project can become several,
// they all have its id.
export function buildSlides(project) {
    setLanguage(project.language);
    const context = {initial: (text) => initialPicture(text, project.theme)};
    return project.slides.filter((slide) => !slide.hidden).flatMap((slide) => {
        const photo = HEADER_PHOTO.includes(slide.layout) ? slide.photo : null;
        return [LAYOUTS[slide.layout].build(slide.data, context)].flat().map((spec, i) => ({
            photo: i ? null : photo,
            ...spec,
            id: slide.id,
            transition: slide.transition || "",
            seconds: slide.seconds || project.seconds,
        }));
    });
}
