// Slide layouts that only exist in this app: photos in a grid or over the whole picture, one large quote and the free
// canvas. They draw inside the content area of the design, so every design can use them.

import {alpha, inkOn, luminance} from "./themes.js";
import {clamp01, easeOut, easeOutBack, H, heart, roundRect, star, W} from "./draw.js";

// contentBox is the part of the picture a design leaves for the slide.
export function contentBox(r) {
    return {x: r.pad, y: r.top, w: r.width, h: r.bottom - r.top};
}

// wholeBox is what a background picture covers: the screen of a device, the content of designs with a thing in front, or
// the whole picture.
function wholeBox(r) {
    const {screen, box, clip} = r.design;
    return screen || (box || clip ? contentBox(r) : {x: 0, y: 0, w: W, h: H});
}

// backdrop draws a picture behind the content. dim from 0 to 1 darkens it, so that text stays readable.
function backdrop(r, ctx, photo, lt, dim) {
    const {x, y, w, h, r: round} = wholeBox(r);
    ctx.save();
    roundRect(ctx, x, y, w, h, round ?? 0);
    ctx.clip();
    // It moves closer very slowly.
    const zoom = 1 + 0.012 * Math.max(lt, 0);
    ctx.translate(x + w / 2, y + h / 2);
    ctx.scale(zoom, zoom);
    r.drawImage(ctx, photo, -w / 2, -h / 2, w, h, {radius: 0, frame: false});
    ctx.restore();
    if (dim > 0) {
        ctx.fillStyle = alpha(r.theme.background, dim);
        roundRect(ctx, x, y, w, h, round ?? 0);
        ctx.fill();
    }
}

// fitText returns the largest size up to size at which text fits into w and h, and how high it is then.
function fitText(r, ctx, text, {size, w, h, ...opts}) {
    const smallest = 18;
    for (; ; size -= Math.max(2, Math.round(size * 0.04))) {
        const height = r.text(ctx, text, 0, 0, {...opts, size, minSize: size, maxWidth: w, maxLines: 60, dry: true});
        const longest = Math.max(...String(text).split(/\s+/).map((word) => r.textWidth(ctx, word, size)));
        if ((height <= h && longest <= w) || size <= smallest) {
            return {size, height};
        }
    }
}

function gallery(r, ctx, s, lt) {
    const photos = [s.photo, ...s.photos].filter(Boolean).slice(0, 4);
    const th = r.theme;
    if (s.arrange === "full") {
        // One after another, so every picture gets the whole space.
        const each = r.endOf(r.index) / Math.max(photos.length, 1);
        photos.forEach((photo, i) => {
            const p = i ? easeOut(clamp01((lt - i * each) / 0.6)) : 1;
            if (p > 0 && (i === photos.length - 1 || lt < (i + 1) * each + 0.7)) {
                ctx.save();
                ctx.globalAlpha *= p;
                backdrop(r, ctx, photo, lt - i * each, 0);
                ctx.restore();
            }
        });
        if (!s.title && !s.caption) {
            return;
        }
        const {x, w} = contentBox(r);
        const inner = w - 80;
        const title = {size: 84, color: th.title, align: "center", maxLines: 2, maxWidth: inner};
        const caption = {size: 42, color: th.text, align: "center", maxLines: 3, maxWidth: inner};
        const titleH = s.title ? r.text(ctx, s.title, 0, 0, {...title, dry: true}) : 0;
        const captionH = s.caption ? r.text(ctx, s.caption, 0, 0, {...caption, dry: true}) + (titleH ? 14 : 0) : 0;
        const h = titleH + captionH + 64;
        const y = r.bottom - h;
        r.appear(ctx, lt, 0.4, () => {
            ctx.fillStyle = alpha(th.panel, 0.88);
            roundRect(ctx, x, y, w, h, r.design.radius ?? 32);
            ctx.fill();
            if (s.title) {
                r.text(ctx, s.title, x + w / 2, y + 32, title);
            }
            if (s.caption) {
                r.text(ctx, s.caption, x + w / 2, y + 32 + titleH + (titleH ? 14 : 0), caption);
            }
        });
        return;
    }

    let y = r.title(ctx, s.title, lt) + (s.title ? 40 : 0);
    const caption = {size: 42, color: th.muted, align: "center", maxLines: 3, maxWidth: r.width - 60};
    const captionH = s.caption ? r.text(ctx, s.caption, 0, 0, {...caption, dry: true}) + 40 : 0;
    const gap = 20;
    const n = photos.length;
    const room = r.bottom - y - captionH;
    const half = (r.width - gap) / 2;
    const low = (room - gap) / 2;
    const cells = {
        0: [],
        1: [[0, 0, r.width, room]],
        2: [[0, 0, r.width, low], [0, low + gap, r.width, low]],
        3: [[0, 0, r.width, low], [0, low + gap, half, low], [half + gap, low + gap, half, low]],
        4: [[0, 0, half, low], [half + gap, 0, half, low], [0, low + gap, half, low], [half + gap, low + gap, half, low]],
    }[n];
    cells.forEach(([cx, cy, w, h], i) => r.appear(ctx, lt, 0.15 + i * 0.15, () => r.drawImage(ctx, photos[i], r.pad + cx, y + cy, w, h)));
    y += room;
    if (s.caption) {
        r.appear(ctx, lt, 0.7, () => r.text(ctx, s.caption, W / 2, y + 30, caption));
    }
}

function quote(r, ctx, s, lt) {
    const th = r.theme;
    let y = r.title(ctx, s.title, lt) + (s.title ? 30 : 0);
    y = r.photo(ctx, s, lt, y, 420);
    const framed = !!r.design.panel;
    const inset = framed ? 56 : 10;
    const w = r.width - 2 * inset;
    const author = {size: 46, color: th.highlight, align: "center", maxLines: 2, maxWidth: w};
    const authorH = s.author ? r.text(ctx, s.author, 0, 0, {...author, dry: true}) + 40 : 0;
    const markH = 150;
    const room = r.bottom - y - authorH - markH - 2 * inset;
    const opts = {color: th.text, align: "center", lineHeight: 1.16, balance: true};
    const {size, height} = fitText(r, ctx, s.text || "…", {...opts, size: 96, w, h: room});
    const h = markH + height + authorH + 2 * inset;
    const top = y + Math.max(0, r.bottom - y - h) * 0.42;
    r.appear(ctx, lt, 0.1, () => {
        r.panel(ctx, r.pad, top, r.width, h);
        r.text(ctx, "“", W / 2, top + inset - 10, {size: 260, minSize: 200, color: th.highlight, align: "center"});
    });
    r.appear(ctx, lt, 0.35, () => r.text(ctx, s.text || "…", W / 2, top + inset + markH, {...opts, size, minSize: size, maxWidth: w, maxLines: 60}));
    if (s.author) {
        r.appear(ctx, lt, 0.8, () => r.text(ctx, s.author, W / 2, top + inset + markH + height + 40, author));
    }
}

// colorOf returns a color of the theme, or the color itself.
const colorOf = (theme, color) => theme[color] || color || theme.text;

const SHAPES = {
    rect: (ctx, w, h) => roundRect(ctx, -w / 2, -h / 2, w, h, Math.min(w, h) * 0.12),
    pill: (ctx, w, h) => roundRect(ctx, -w / 2, -h / 2, w, h, Math.min(w, h) / 2),
    circle: (ctx, w, h) => {
        ctx.beginPath();
        ctx.ellipse(0, 0, w / 2, h / 2, 0, 0, Math.PI * 2);
    },
    star: (ctx, w, h) => {
        ctx.scale(w / 200, h / 200);
        star(ctx, 0, 0, 100, 44, 5);
    },
    heart: (ctx, w, h) => {
        ctx.scale(w / 200, h / 200);
        heart(ctx, 0, 0, 90);
    },
};

// BLOCK_SHAPES and BLOCK_ENTERS are what the editor offers for the blocks of the free canvas. "design" isn't one of the
// ways in ENTER, so the design decides.
export const BLOCK_SHAPES = {rect: "Rectangle", pill: "Pill", circle: "Circle", star: "Star", heart: "Heart"};
export const BLOCK_ENTERS = {design: "Like the design", fade: "Fade in", pop: "Pop up", left: "From the left", right: "From the right", spin: "Spin", none: "Already there"};

// The ways a block can come in. p goes from 0 to 1.
const ENTER = {
    none: () => {},
    fade: (ctx, p) => {
        ctx.globalAlpha *= easeOut(p);
    },
    pop: (ctx, p) => {
        const scale = Math.max(easeOutBack(p), 0);
        ctx.globalAlpha *= clamp01(p * 3);
        ctx.scale(scale, scale);
    },
    left: (ctx, p) => {
        ctx.globalAlpha *= clamp01(p * 2);
        ctx.translate(-(1 - easeOut(p)) * 500, 0);
    },
    right: (ctx, p) => {
        ctx.globalAlpha *= clamp01(p * 2);
        ctx.translate((1 - easeOut(p)) * 500, 0);
    },
    spin: (ctx, p) => {
        const e = easeOut(p);
        ctx.globalAlpha *= clamp01(p * 2);
        ctx.rotate((1 - e) * -Math.PI);
        ctx.scale(e, e);
    },
};

function drawBlock(r, ctx, block, w, h) {
    const th = r.theme;
    switch (block.type) {
        case "image":
            if (block.round) {
                const size = Math.min(w, h);
                r.drawImage(ctx, block.image, -size / 2, -size / 2, size, size, {circle: true});
            } else {
                r.drawImage(ctx, block.image, -w / 2, -h / 2, w, h);
            }
            break;
        case "emoji":
            // Emojis come from the device, our fonts have none.
            ctx.font = `${Math.min(w, h) * 0.84}px "Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", sans-serif`;
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillStyle = th.text;
            ctx.fillText(block.text || "✨", 0, Math.min(w, h) * 0.05);
            break;
        case "shape":
            ctx.fillStyle = colorOf(th, block.color);
            (SHAPES[block.shape] || SHAPES.rect)(ctx, w, h);
            ctx.fill();
            break;
        default: {
            const surface = block.surface && colorOf(th, block.surface);
            const inset = surface ? Math.min(32, w * 0.1, h * 0.1) : 0;
            if (surface) {
                ctx.fillStyle = surface;
                roundRect(ctx, -w / 2, -h / 2, w, h, r.design.radius ?? 28);
                ctx.fill();
            }
            let color = colorOf(th, block.color);
            // The same color as its surface would be invisible.
            if (surface && Math.abs(luminance(color) - luminance(surface)) < 0.12) {
                color = inkOn(surface);
            }
            const align = block.align || "center";
            const opts = {color, align, lineHeight: 1.12, balance: align === "center"};
            const inner = w - 2 * inset;
            const {size, height} = fitText(r, ctx, block.text || "Text", {...opts, size: block.size || 80, w: inner, h: h - 2 * inset});
            const x = align === "left" ? -inner / 2 : align === "right" ? inner / 2 : 0;
            r.text(ctx, block.text || "Text", x, -height / 2, {...opts, size, minSize: size, maxWidth: inner, maxLines: 60});
        }
    }
}

// free draws blocks wherever they were put. Their places are shares of the content area, so they stay inside of it in
// every design.
function free(r, ctx, s, lt) {
    if (s.photo) {
        backdrop(r, ctx, s.photo, lt, s.dim ?? 0.35);
    }
    r.title(ctx, s.title, lt);
    const box = contentBox(r);
    s.blocks.forEach((block, i) => {
        const start = block.delay ?? 0.2 + i * 0.12;
        const p = clamp01((lt - start) / 0.6);
        if (p <= 0 && block.enter !== "none") {
            return;
        }
        const draw = () => {
            ctx.rotate(((block.rotate || 0) * Math.PI) / 180);
            ctx.globalAlpha *= block.opacity ?? 1;
            drawBlock(r, ctx, block, block.w * box.w, block.h * box.h);
        };
        ctx.save();
        ctx.translate(box.x + block.x * box.w, box.y + block.y * box.h);
        if (ENTER[block.enter]) {
            ENTER[block.enter](ctx, p);
            draw();
        } else {
            // The way of the design.
            r.appear(ctx, lt, start, draw);
        }
        ctx.restore();
    });
}

export const EXTRA_LAYOUTS = {gallery, quote, free};
