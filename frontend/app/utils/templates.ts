import { defaultProject, makeSlide, presetTheme } from "~/engine";
import type { Project, Slide } from "~/engine";

export interface Template {
  key: string;
  label: string;
  text: string;
  // name is what a new wrapped from it is called.
  name: string;
  design: string;
  preset: string;
  slides: () => Slide[];
}

const year = new Date().getFullYear();
const person = (name: string) => ({ name, image: null });

export const TEMPLATES: Template[] = [
  {
    key: "year",
    label: "Year in review",
    name: `My ${year}`,
    text: "Numbers, months, top lists and a summary.",
    design: "glow",
    preset: "holo",
    slides: () => [
      makeSlide("cover", { kicker: "My year", name: "Your name" }),
      makeSlide("stats", { title: `${year} in numbers` }),
      makeSlide("compare"),
      makeSlide("chart"),
      makeSlide("list", {
        title: "Top songs",
        items: [
          { label: "Song on repeat", value: "312", detail: "plays" },
          { label: "Summer anthem", value: "254", detail: "plays" },
          { label: "Guilty pleasure", value: "198", detail: "plays" },
          { label: "Late night song", value: "143", detail: "plays" },
          { label: "The slow one", value: "97", detail: "plays" },
        ],
      }),
      makeSlide("number", { title: "Out and about", number: "1860", suffix: " km", label: "Walked this year", note: "That's Berlin to Rome and a bit" }),
      makeSlide("photos"),
      makeSlide("summary", { subtitle: "Your name" }),
    ],
  },
  {
    key: "friends",
    label: "Friend group",
    name: `The group chat ${year}`,
    text: "Chat numbers, a podium and the best quote.",
    design: "waves",
    preset: "dusk",
    slides: () => [
      makeSlide("cover", { kicker: "The group chat", name: "Our group" }),
      makeSlide("number", { title: "Messages", number: "48213", label: "Messages in the group chat", note: "Half of them after midnight" }),
      makeSlide("list", {
        title: "Who wrote the most",
        items: [
          { label: "Sam", value: "18204", detail: "messages" },
          { label: "Kim", value: "15010", detail: "messages" },
          { label: "Alex", value: "9480", detail: "messages" },
        ],
      }),
      makeSlide("text", { title: "Quote of the year", style: "quote", text: "I'll be there in five minutes", author: "Sam, 45 minutes later" }),
      makeSlide("photos"),
      makeSlide("spotlight", {
        title: "Friends of the year",
        message: "It was close!",
        people: [person("Kim"), person("Sam"), person("Alex")],
        stats: [{ label: "Times on time", value: "31", value2: "0", value3: "12" }, { label: "Snacks brought", value: "18", value2: "22", value3: "3" }],
      }),
      makeSlide("text", { title: "Same again next year?", text: "Thanks for another year of this.\n\nSee you in January!" }),
    ],
  },
  {
    key: "club",
    label: "Club or team",
    name: `Our club ${year}`,
    text: "Events, members and a big announcement.",
    design: "shapes",
    preset: "poster",
    slides: () => [
      makeSlide("cover", { kicker: "Our club", name: "Club name" }),
      makeSlide("stats", {
        title: `${year} stats`,
        rows: [{ label: "Events", value: "48" }, { label: "Visitors", value: "1,306" }, { label: "Members", value: "112" }, { label: "New members", value: "27" }],
      }),
      makeSlide("chart", { title: "Busiest month", highlight: "July", sub: "184 visitors at 6 events", bars: ["J", "F", "M", "A", "M", "J", "J", "A", "S", "O", "N", "D"].map((label, i) => ({ label, value: String([70, 82, 95, 110, 124, 151, 184, 162, 118, 90, 64, 56][i]) })) }),
      makeSlide("list", {
        title: "Biggest events",
        items: [
          { label: "Summer party", value: "96", detail: "visitors" },
          { label: "Season opening", value: "71", detail: "visitors" },
          { label: "Winter walk", value: "64", detail: "visitors" },
          { label: "Quiz night", value: "52", detail: "visitors" },
        ],
      }),
      makeSlide("spotlight"),
      makeSlide("summary", {
        subtitle: "Club name",
        stats: [{ label: "Events", value: "48" }, { label: "Visitors", value: "1,306" }, { label: "Members", value: "112" }, { label: "New members", value: "27" }],
        listA: "Most active",
        itemsA: [{ label: "Alex" }, { label: "Kim" }, { label: "Sam" }],
        listB: "Biggest events",
        itemsB: [{ label: "Summer party" }, { label: "Season opening" }, { label: "Winter walk" }],
        people: [person("Alex")],
      }),
    ],
  },
  { key: "blank", label: "Blank", text: "Just a cover. The rest is up to you.", name: `Wrapped ${year}`, design: "lavalamp", preset: "galaxy", slides: () => [makeSlide("cover", { kicker: "" })] },
];

// fromTemplate makes a project from a template. taken are the names that are used already, the new one gets a number then.
export function fromTemplate(template: Template, taken: string[] = []): Project {
  let title = template.name;
  for (let n = 2; taken.includes(title); n++) title = `${template.name} (${n})`;
  return { ...defaultProject(), title, theme: presetTheme(template.design, template.preset), slides: template.slides() };
}
