<script setup lang="ts">
import { buildSlides, H, loadFont, loadLanguage, Renderer, W } from "~/engine";

// A still of the first slide of a template, in its design.
const { template } = defineProps<{ template: Template }>();
const canvas = useTemplateRef<HTMLCanvasElement>("canvas");

onMounted(async () => {
  const project = fromTemplate(template);
  const big = Object.assign(document.createElement("canvas"), { width: W, height: H });
  // Initial pictures are data addresses, nothing has to be loaded.
  const renderer = new Renderer(big, { resolveImage: (ref) => ref });
  await Promise.all([loadFont(project.theme.font), loadLanguage(project.language)]);
  const slides = buildSlides(project);
  renderer.setSlides(slides, project.theme, project.transitionSpeed, project.seed);
  await renderer.preload();
  renderer.drawFrame(renderer.stillOf(0));
  const target = canvas.value;
  if (!target) return;
  const ctx = target.getContext("2d")!;
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(big, 0, 0, target.width, target.height);
});
</script>

<template>
  <canvas ref="canvas" width="216" height="384" class="aspect-9/16 rounded-md bg-elevated ring-1 ring-black/10 dark:ring-white/10" aria-hidden="true" />
</template>
