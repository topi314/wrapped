<script setup lang="ts">
import { presetTheme } from "~/engine";

// Three wrappeds that really play, each in another design.
const shows = [
  { template: "friends", design: "phone", preset: "grape", from: 2, class: "-rotate-8 translate-x-[18%] translate-y-[6%]" },
  { template: "year", design: "glow", preset: "holo", from: 0, class: "z-10" },
  { template: "club", design: "retro", preset: "color", from: 3, class: "rotate-8 -translate-x-[18%] translate-y-[6%]" },
];
const canvases = useTemplateRef<HTMLCanvasElement[]>("canvases");
const players: Player[] = [];
const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
let timer = 0;
let watcher: IntersectionObserver | null = null;

onMounted(async () => {
  shows.forEach((show, i) => {
    const project = fromTemplate(TEMPLATES.find((t) => t.key === show.template)!);
    project.theme = presetTheme(show.design, show.preset);
    project.music.source = "none";
    const player = new Player(canvases.value![i]!, false);
    player.show(project);
    players.push(player);
  });
  await Promise.all(players.map((player) => player.ready()));
  players.forEach((player, i) => player.jump(shows[i]!.from));
  if (still) return;
  // Only while somebody can see them.
  watcher = new IntersectionObserver(([entry]) => {
    clearInterval(timer);
    players.forEach((player) => player.pause());
    if (entry!.isIntersecting) {
      const go = () => !document.hidden && players.forEach((player) => !player.state.playing && player.play());
      go();
      timer = window.setInterval(go, 1000);
    }
  });
  watcher.observe(canvases.value![1]!);
});

onBeforeUnmount(() => {
  clearInterval(timer);
  watcher?.disconnect();
  players.forEach((player) => player.close());
});
</script>

<template>
  <div class="grid grid-cols-3 items-center" aria-hidden="true">
    <canvas v-for="show in shows" :key="show.design" ref="canvases" width="1080" height="1920" class="w-full rounded-[7%/4%] bg-elevated shadow-2xl ring-1 ring-white/10" :class="show.class" />
  </div>
</template>
