<script setup lang="ts">
import { buildSlides, defaultProject, DESIGN_INFO, H, LAYOUTS, loadFont, makeSlide, presetTheme, Renderer, W } from "~/engine";
import type { Slide } from "~/engine";

// Every layout in every design, to see what a change does. Only the dev server has this page, see nuxt.config.ts.
// ?design=glow only shows one design, ?layout=list one layout.
const query = useRoute().query;
const designs = Object.keys(DESIGN_INFO).filter((key) => !query.design || key === query.design);

const variants: [string, Slide][] = Object.entries(LAYOUTS).filter(([key]) => !query.layout || key === query.layout).flatMap(([key, layout]) => {
  const style = layout.fields.find((field) => field.key === "style");
  return Object.keys(style?.options ?? { "": "" }).map((value): [string, Slide] => [`${key} ${value}`, makeSlide(key, value ? { style: value } : {})]);
});
const people = ["Alex", "Kim", "Sam"].map((name) => ({ name, image: null }));
if (!query.layout || query.layout === "spotlight") variants.push(["spotlight podium", makeSlide("spotlight", { people, reveal: "design" })]);

const canvases = useTemplateRef<HTMLCanvasElement[]>("canvases");
const done = ref(false);

onMounted(async () => {
  const canvas = Object.assign(document.createElement("canvas"), { width: W, height: H });
  const renderer = new Renderer(canvas, { resolveImage: (ref) => ref });
  let i = 0;
  for (const design of designs) {
    const theme = presetTheme(design);
    await loadFont(theme.font);
    for (const [, slide] of variants) {
      const project = { ...defaultProject(), language: "en", theme, slides: [slide] };
      const slides = buildSlides(project);
      renderer.setSlides(slides, theme);
      await renderer.preload();
      const index = slides.length - 1;
      renderer.drawFrame(renderer.stillOf(index));
      canvases.value![i++]!.getContext("2d")!.drawImage(canvas, 0, 0, 216, 384);
    }
  }
  done.value = true;
});
</script>

<template>
  <main class="space-y-6 p-4" :data-done="done">
    <section v-for="design in designs" :key="design">
      <h2 class="font-semibold">{{ DESIGN_INFO[design]!.label }}</h2>
      <div class="flex flex-wrap gap-2">
        <figure v-for="[name] in variants" :key="name">
          <canvas ref="canvases" width="216" height="384" class="h-80 rounded" />
          <figcaption class="text-xs text-muted">{{ name }}</figcaption>
        </figure>
      </div>
    </section>
  </main>
</template>
