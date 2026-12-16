// The layouts a slide can have. Each one describes its form in the editor and turns what was typed in into what the
// renderer draws. A new layout is one entry here, and its drawing code in extra.js when none of the existing kinds fits.
//
//   label, icon, help     how the editor shows it
//   fields                the form, see the types below
//   defaults              the content of a new slide
//   name(data)            what the list of slides calls it, the title without one
//   build(data, context)  returns one or more slide specs, see slides.js for the context
//
// Types of fields: text, textarea, image, images, select (options), toggle, range (min, max, step), rows (columns) and blocks, the
// free canvas.
// A field with when(data) is only shown if that returns true. max limits letters, rows or pictures.

import {t} from "./i18n.js";
import {titleCase} from "./draw.js";

// parseAmount reads a number however somebody typed it, like 1,234 or 1.234,5 or 12k. It is NaN for other text.
export function parseAmount(text) {
    const str = String(text ?? "").trim();
    let digits = (str.match(/-?\d[\d.,\s'’]*/)?.[0] || "").replace(/[\s'’]/g, "").replace(/[.,]+$/, "");
    if (!digits) {
        return NaN;
    }
    const last = Math.max(digits.lastIndexOf("."), digits.lastIndexOf(","));
    const both = digits.includes(".") && digits.includes(",");
    // One separator with three digits behind it groups thousands, like the same one several times.
    if (both || (last >= 0 && !/^-?[1-9]\d{0,2}([.,])\d{3}(\1\d{3})*$/.test(digits))) {
        digits = digits.slice(0, last).replace(/[.,]/g, "") + "." + digits.slice(last + 1);
    } else {
        digits = digits.replace(/[.,]/g, "");
    }
    const factor = {k: 1e3, m: 1e6, b: 1e9}[str.match(/\d\s?([kmb])\b/i)?.[1].toLowerCase()] || 1;
    return Number(digits) * factor;
}

const clean = (text) => String(text ?? "").trim();
// filled drops the rows nobody typed anything into.
const filled = (rows, ...keys) => (Array.isArray(rows) ? rows : []).filter((row) => keys.some((key) => clean(row?.[key])));
const amountOf = (text) => Math.max(parseAmount(text) || 0, 0);

const TITLE = {key: "title", type: "text", label: "Title", max: 80};

// rankedItem is a row of a list. Some designs show the value on its own, the others put it in front of the detail.
function rankedItem({label, detail, value, image}) {
    return {
        label: clean(label), image: image || null, value: clean(value), unit: clean(detail), amount: amountOf(value),
        sub: [clean(value), clean(detail)].filter(Boolean).join(" "),
    };
}

export const LAYOUTS = {
    cover: {
        label: "Cover",
        icon: "i-lucide-sparkles",
        help: "The opening: a large number or word with a picture.",
        fields: [
            {key: "kicker", type: "text", label: "Small line on top", max: 40, placeholder: "Our year"},
            {key: "big", type: "text", label: "Large text", max: 12, placeholder: "2026"},
            {key: "title", type: "text", label: "Below it", max: 24, placeholder: "WRAPPED"},
            {key: "name", type: "text", label: "Who or what it is about", max: 80},
            {key: "image", type: "image", label: "Picture"},
            {key: "shape", type: "select", label: "Shape of the picture", options: {round: "Round", wide: "Large"}, when: (d) => !!d.image},
        ],
        defaults: () => ({kicker: "Our year", big: String(new Date().getFullYear()), title: "WRAPPED", name: "", image: null, shape: "round"}),
        name: (d) => [clean(d.big), clean(d.title)].filter(Boolean).join(" "),
        build: (d, {initial}) => ({
            kind: "intro", kicker: clean(d.kicker), year: clean(d.big), title: clean(d.title), clubName: clean(d.name),
            // The mark makes it different from the same letter for a person, because covers have their own shape.
            avatar: d.image || `${initial(d.name || d.title || d.big)}#cover`,
            photo: d.shape === "wide" ? d.image : null,
        }),
    },

    list: {
        label: "Ranked list",
        icon: "i-lucide-list-ordered",
        help: "A top list, with or without pictures and numbers.",
        fields: [
            TITLE,
            {key: "subtitle", type: "text", label: "Below the title", max: 80},
            {
                key: "style", type: "select", label: "Look",
                options: {plain: "Only text", thumbs: "Small pictures", avatars: "Round pictures", hero: "One large picture on top", circles: "Bubbles on top", columns: "Two columns, for long lists"},
            },
            {key: "hero", type: "image", label: "Large picture", when: (d) => d.style === "hero"},
            {key: "heroLabel", type: "text", label: "Label on the picture", max: 40, when: (d) => d.style === "hero" && !!d.hero},
            {key: "ranks", type: "toggle", label: "Number the rows", when: (d) => d.style !== "columns"},
            {key: "values", type: "toggle", label: "Show values large", when: (d) => d.style !== "columns"},
            {
                key: "items", type: "rows", label: "Rows", max: 50, hint: "Ten fit on a slide. Two columns continue on more slides and count down to the first place.",
                columns: [
                    {key: "label", label: "Name", max: 80, wide: true},
                    {key: "value", label: "Value", max: 20},
                    {key: "detail", label: "Detail", max: 60},
                    {key: "image", type: "image", label: "Picture", when: (d) => !["plain", "hero"].includes(d.style)},
                ],
            },
        ],
        defaults: () => ({
            title: "Top 5", subtitle: "", style: "plain", ranks: true, values: false, hero: null, heroLabel: "",
            items: [{label: "First place", value: "50", detail: "times"}, {label: "Second place", value: "40", detail: "times"}, {label: "Third place", value: "30", detail: "times"}],
        }),
        build(d, {initial}) {
            const items = filled(d.items, "label", "value", "image").map(rankedItem);
            const base = {kind: "ranked", style: d.style, title: clean(d.title), subtitle: clean(d.subtitle), ranks: d.ranks !== false, values: d.values || undefined};
            if (d.style === "columns") {
                // They count down, so the best come last.
                const slides = [];
                for (let first = 0; first < Math.max(items.length, 1); first += 10) {
                    const part = items.slice(first, first + 10).map((item) => ({...item, image: item.image || initial(item.label)}));
                    const places = items.length > 10 ? `#${first + 1} – #${first + part.length}` : "";
                    slides.unshift({...base, first, subtitle: [base.subtitle, places].filter(Boolean).join(" · "), items: part});
                }
                return slides;
            }
            return {
                ...base, items: items.slice(0, 10), hero: d.style === "hero" ? d.hero : null, heroLabel: clean(d.heroLabel),
                // Without a picture there is nothing to put into the bubbles.
                style: d.style === "circles" && !items.some((item) => item.image) ? "plain" : d.style,
            };
        },
    },

    number: {
        label: "Big number",
        icon: "i-lucide-hash",
        help: "One number that counts up, with a sentence and an optional list.",
        fields: [
            TITLE,
            {key: "number", type: "text", label: "Number", max: 16},
            {key: "suffix", type: "text", label: "Right behind it", max: 6, placeholder: "%"},
            {key: "label", type: "text", label: "What it counts", max: 120},
            {key: "note", type: "text", label: "Extra line", max: 100},
            {
                key: "items", type: "rows", label: "List below (optional)", max: 5,
                columns: [{key: "label", label: "Name", max: 80, wide: true}, {key: "value", label: "Value", max: 20}, {key: "detail", label: "Detail", max: 60}, {key: "image", type: "image", label: "Picture"}],
            },
        ],
        defaults: () => ({title: "Big number", number: "1234", suffix: "", label: "Things we did this year", note: "", items: []}),
        build: (d) => ({
            kind: "newbies", title: clean(d.title), number: parseAmount(d.number) || 0, suffix: clean(d.suffix), numberLabel: clean(d.label), sub: clean(d.note),
            items: filled(d.items, "label", "value", "image").map(rankedItem),
        }),
    },

    compare: {
        label: "Comparison",
        icon: "i-lucide-trending-up",
        help: "Before and after. The change in percent is calculated.",
        fields: [
            TITLE,
            {key: "rows", type: "rows", label: "Rows", max: 5, columns: [{key: "label", label: "Name", max: 60, wide: true}, {key: "from", label: "Before", max: 16}, {key: "to", label: "After", max: 16}]},
        ],
        defaults() {
            const year = new Date().getFullYear();
            return {title: `${year} vs ${year - 1}`, rows: [{label: "Books read", from: "8", to: "12"}, {label: "Cups of coffee", from: "730", to: "512"}]};
        },
        build: (d) => ({
            kind: "growth", title: clean(d.title),
            rows: filled(d.rows, "label", "from", "to").map(({label, from, to}) => {
                const [before, after] = [parseAmount(from) || 0, parseAmount(to) || 0];
                const pct = before ? Math.round(((after - before) / Math.abs(before)) * 100) : after > 0 ? 100 : 0;
                return {label: clean(label), pct, from: clean(from) || "0", to: clean(to) || "0"};
            }),
        }),
    },

    chart: {
        label: "Bar chart",
        icon: "i-lucide-chart-column",
        help: "Bars, for example for every month. The highest one stands out.",
        fields: [
            TITLE,
            {key: "highlight", type: "text", label: "Large text", max: 40, placeholder: "The highest bar"},
            {key: "sub", type: "text", label: "Below it", max: 80},
            {key: "bars", type: "rows", label: "Bars", max: 24, columns: [{key: "label", label: "Label", max: 12, wide: true}, {key: "value", label: "Value", max: 16}]},
        ],
        defaults: () => ({
            title: "Busiest month", highlight: "December", sub: "31 evenings out",
            bars: ["J", "F", "M", "A", "M", "J", "J", "A", "S", "O", "N", "D"].map((label, i) => ({label, value: String([8, 10, 13, 12, 18, 22, 26, 24, 17, 15, 19, 31][i])})),
        }),
        build(d) {
            const bars = filled(d.bars, "label", "value");
            const months = bars.length ? bars.map((bar) => amountOf(bar.value)) : [0];
            const best = months.indexOf(Math.max(...months));
            return {kind: "months", title: clean(d.title), highlight: clean(d.highlight) || clean(bars[best]?.label), sub: clean(d.sub), months, best, letters: bars.length ? bars.map((bar) => clean(bar.label)) : [""]};
        },
    },

    stats: {
        label: "Stats",
        icon: "i-lucide-layout-grid",
        help: "Several numbers with their names.",
        fields: [
            TITLE,
            {key: "subtitle", type: "text", label: "Below the title", max: 80},
            {key: "rows", type: "rows", label: "Numbers", max: 8, columns: [{key: "label", label: "Name", max: 40, wide: true}, {key: "value", label: "Value", max: 20}]},
        ],
        defaults: () => ({title: "In numbers", subtitle: "", rows: [{label: "Trips", value: "7"}, {label: "Photos", value: "2,418"}, {label: "Concerts", value: "5"}, {label: "Pizzas", value: "64"}]}),
        build: (d) => ({kind: "stats", title: clean(d.title), clubName: clean(d.subtitle), rows: filled(d.rows, "label", "value").map((row) => [clean(row.label), clean(row.value)])}),
    },

    spotlight: {
        label: "Spotlight",
        icon: "i-lucide-award",
        help: "Announces one person with a drum roll on two slides. With two or three, each one gets a slide and the podium comes last.",
        fields: [
            TITLE,
            {
                key: "people", type: "rows", label: "Who", max: 3, hint: "The winner comes first. With two or three it becomes a podium.",
                columns: [{key: "name", label: "Name", max: 60, wide: true}, {key: "image", type: "image", label: "Picture"}],
            },
            {key: "message", type: "textarea", label: "Message", max: 160, lines: 2},
            {
                key: "stats", type: "rows", label: "Numbers", max: 6, hint: "They are the clues before the name is revealed.",
                columns: [
                    {key: "label", label: "Name", max: 40, wide: true}, {key: "value", label: "Value", max: 20},
                    {key: "value2", label: "Second", max: 20, when: (d) => filled(d.people, "name", "image").length > 1},
                    {key: "value3", label: "Third", max: 20, when: (d) => filled(d.people, "name", "image").length > 2},
                ],
            },
            {key: "teaser", type: "toggle", label: "Build up suspense before"},
            {key: "reveal", type: "select", label: "Reveal", options: {spotlight: "Spotlight show", design: "Matching the design"}},
        ],
        defaults: () => ({
            title: "Member of the year", people: [{name: "Alex", image: null}], message: "Thanks for always being there!",
            stats: [{label: "Meetups", value: "42"}, {label: "Cakes baked", value: "9"}], teaser: true, reveal: "spotlight",
        }),
        build(d, {initial}) {
            const people = filled(d.people, "name", "image").slice(0, 3).map(({name, image}) => ({name: clean(name) || "?", avatar: image || initial(name)}));
            if (!people.length) {
                people.push({name: "?", avatar: initial("?")});
            }
            const title = clean(d.title);
            const several = people.length > 1;
            // The show for one has its own stage, the one for more is in the design.
            const stage = d.reveal !== "design" && (several ? "design" : "classic");
            const rows = filled(d.stats, "label", "value");
            const stats = rows.map((row) => ({label: clean(row.label), value: clean(row.value)}));
            // Other titles than the standard one aren't translated.
            const standard = title.toLowerCase() === "member of the year";
            const reveal = several
                ? {kind: "podium", title, members: people, message: clean(d.message), stage, stats: rows.map((row) => ({label: clean(row.label), values: [row.value, row.value2, row.value3].slice(0, people.length).map(clean)}))}
                : {kind: "member", title, name: people[0].name, avatar: people[0].avatar, message: clean(d.message), stage, stats};
            if (d.teaser === false) {
                return reveal;
            }
            if (several) {
                // One after the other with the winner last, and then all of them on the podium.
                const places = people.map((person, place) => ({
                    kind: "place", title, place, ...person, stage,
                    stats: rows.map((row) => ({label: clean(row.label), value: clean([row.value, row.value2, row.value3][place])})).filter((stat) => stat.value),
                }));
                return [...places.reverse(), reveal];
            }
            return [
                {
                    kind: "teaser", title, stage, stats, before: t("andThe"), after: t("is"),
                    sentence: standard ? t("memberIs") : `${t("andThe")} ${titleCase(title)} ${t("is")}`,
                },
                reveal,
            ];
        },
    },

    summary: {
        label: "Summary",
        icon: "i-lucide-clipboard-list",
        help: "Everything on one picture to share: numbers, lists and people.",
        fields: [
            TITLE,
            {key: "subtitle", type: "text", label: "Below the title", max: 80},
            {key: "stats", type: "rows", label: "Numbers", max: 4, columns: [{key: "label", label: "Name", max: 40, wide: true}, {key: "value", label: "Value", max: 20}]},
            {key: "listA", type: "text", label: "Title of the first list", max: 40},
            {key: "itemsA", type: "rows", label: "First list", max: 5, columns: [{key: "label", label: "Name", max: 60, wide: true}]},
            {key: "listB", type: "text", label: "Title of the second list", max: 40},
            {key: "itemsB", type: "rows", label: "Second list", max: 5, columns: [{key: "label", label: "Name", max: 60, wide: true}]},
            {key: "peopleTitle", type: "text", label: "Title of the people", max: 40},
            {key: "people", type: "rows", label: "People", max: 3, columns: [{key: "name", label: "Name", max: 60, wide: true}, {key: "image", type: "image", label: "Picture"}]},
        ],
        defaults: () => ({
            title: `${new Date().getFullYear()} wrapped`, subtitle: "", stats: [{label: "Trips", value: "7"}, {label: "Photos", value: "2,418"}, {label: "Concerts", value: "5"}, {label: "Pizzas", value: "64"}],
            listA: "Top songs", itemsA: [{label: "First song"}, {label: "Second song"}, {label: "Third song"}],
            listB: "Top places", itemsB: [{label: "The lake"}, {label: "Grandma's"}, {label: "The office"}],
            peopleTitle: "Member of the year", people: [],
        }),
        build: (d, {initial}) => ({
            kind: "summary", title: clean(d.title), clubName: clean(d.subtitle),
            stats: filled(d.stats, "label", "value").map((row) => ({label: clean(row.label), value: clean(row.value)})),
            lists: [[d.listA, d.itemsA], [d.listB, d.itemsB]].map(([title, items]) => ({title: clean(title), items: filled(items, "label").map((row) => clean(row.label))})).filter((list) => list.items.length),
            memberTitle: clean(d.peopleTitle),
            members: filled(d.people, "name", "image").map(({name, image}) => ({name: clean(name), avatar: image || initial(name)})),
        }),
    },

    text: {
        label: "Text",
        icon: "i-lucide-text-quote",
        help: "Paragraphs, or one large quote.",
        fields: [
            TITLE,
            {key: "style", type: "select", label: "Look", options: {paragraphs: "Paragraphs", quote: "One large quote"}},
            {key: "text", type: "textarea", label: "Text", max: 1500, lines: 7, hint: "An empty line starts a new paragraph."},
            {key: "author", type: "text", label: "Who said it", max: 60, when: (d) => d.style === "quote"},
        ],
        defaults: () => ({title: "Thank you", style: "paragraphs", text: "What a year!\n\nThanks to everybody who was part of it.", author: ""}),
        build: (d) => (d.style === "quote"
            ? {kind: "quote", title: clean(d.title), text: clean(d.text), author: clean(d.author)}
            : {kind: "text", title: clean(d.title), paragraphs: clean(d.text).split(/\n\s*\n/).map((p) => p.trim()).filter(Boolean)}),
    },

    photos: {
        label: "Photos",
        icon: "i-lucide-images",
        help: "One to four pictures.",
        fields: [
            TITLE,
            {key: "photos", type: "images", label: "Pictures", max: 4},
            {key: "style", type: "select", label: "Look", options: {scattered: "Scattered", grid: "Grid", full: "Full screen, one after another"}},
            {key: "caption", type: "text", label: "Caption", max: 160},
        ],
        defaults: () => ({title: "Best moments", photos: [], style: "scattered", caption: ""}),
        build: (d) => ({
            kind: d.style === "grid" || d.style === "full" ? "gallery" : "photo",
            arrange: d.style, title: clean(d.title), caption: clean(d.caption), photos: (d.photos || []).filter(Boolean),
        }),
    },

    free: {
        label: "Free canvas",
        icon: "i-lucide-shapes",
        help: "Put text, pictures, emojis and shapes wherever you want.",
        fields: [
            {key: "title", type: "text", label: "Title (optional)", max: 80},
            {key: "background", type: "image", label: "Background picture"},
            {key: "dim", type: "range", label: "Darken the background", min: 0, max: 0.9, step: 0.05, when: (d) => !!d.background},
            {key: "blocks", type: "blocks", label: "Blocks", max: 30},
        ],
        defaults: () => ({
            title: "", background: null, dim: 0.35,
            blocks: [
                {id: "a", type: "text", text: "Drag me around", x: 0.5, y: 0.3, w: 0.9, h: 0.2, size: 120, color: "title", align: "center", enter: "pop"},
                {id: "b", type: "emoji", text: "🎉", x: 0.5, y: 0.6, w: 0.35, h: 0.2, enter: "spin"},
            ],
        }),
        name: (d) => clean(d.title) || clean((d.blocks || []).find((b) => b.type === "text" && clean(b.text))?.text).split("\n")[0],
        build: (d) => ({
            kind: "free", title: clean(d.title), photo: d.background || null, dim: d.dim,
            // Pictures that aren't picked yet have nothing to show.
            blocks: (d.blocks || []).filter((b) => b.type !== "image" || b.image),
        }),
    },
};

// HEADER_PHOTO are the layouts that can have a picture above their content.
export const HEADER_PHOTO = ["number", "compare", "chart", "stats", "summary", "text"];

// slideName is what the editor calls a slide.
export function slideName({layout, data}) {
    const info = LAYOUTS[layout];
    return (info.name ? info.name(data) : clean(data.title)) || info.label;
}
