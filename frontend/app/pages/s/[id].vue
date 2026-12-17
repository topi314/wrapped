<script setup lang="ts">
import { normalizeProject } from "~/engine";

// A shared wrapped, over the whole screen like a story.
const route = useRoute();
const canvas = useTemplateRef("canvas");
const player = shallowRef<Player | null>(null);
const state = ref<"loading" | "ready" | "watching" | "failed">("loading");
const problem = ref("");
const title = ref("Wrapped");
const background = ref("#131218");
const exporting = ref(false);
const link = shareURL(String(route.params.id));
const canShare = "share" in navigator;
const copied = ref(false);

useHead({ title, meta: [{ name: "theme-color", content: background }] });

onMounted(async () => {
  try {
    const share = await api.share(String(route.params.id));
    const project = normalizeProject(share.project);
    const made = new Player(canvas.value!, false);
    made.assets.online = String(route.params.id);
    made.show(project);
    player.value = made;
    title.value = project.title || "Wrapped";
    background.value = String(project.theme.background);
    await made.ready();
    state.value = "ready";
  } catch (error) {
    problem.value = errorMessage(error);
    state.value = "failed";
  }
});
onBeforeUnmount(() => player.value?.close());

// hints shows for a moment what tapping the sides and the middle does.
const hints = ref(false);
let hintTimer = 0;

// Sound is only allowed after a tap, so it waits for one.
function start() {
  state.value = "watching";
  player.value!.restart();
  hints.value = true;
  clearTimeout(hintTimer);
  hintTimer = window.setTimeout(() => (hints.value = false), 750);
}
onBeforeUnmount(() => clearTimeout(hintTimer));

// Taps go back on the left, on on the right, and pause or play in the middle.
type Zone = "back" | "pause" | "next";
function zoneOf(event: PointerEvent): Zone {
  const area = (event.currentTarget as HTMLElement).getBoundingClientRect();
  const x = (event.clientX - area.left) / area.width;
  return x < 0.3 ? "back" : x > 0.7 ? "next" : "pause";
}

// hovered is the zone under the mouse, which gets an arrow. Touch has no hover.
const hovered = ref<Zone | null>(null);
function move(event: PointerEvent) {
  hovered.value = event.pointerType === "mouse" && state.value === "watching" ? zoneOf(event) : null;
}

const toggle = () => (player.value!.state.playing ? player.value!.pause() : player.value!.play(false));

const next = () => player.value!.go(player.value!.state.index + 1);

function back() {
  const { state: shown, renderer } = player.value!;
  // Like in music players: a moment into the slide, back means its beginning.
  const started = shown.time - renderer.startOf(shown.index) > 2 && shown.index === 0;
  player.value!.go(started ? 0 : Math.max(shown.index - 1, 0));
}

// Touching: a tap on the side goes on or back, a swipe too, and holding it pauses.
const HOLD = 250;
// holding is true while a hold pauses, which shows no play button.
const holding = ref(false);
let touch: { id: number; x: number; y: number; timer: number; held: boolean } | null = null;

function down(event: PointerEvent) {
  if (state.value !== "watching" || event.button !== 0 || touch || player.value!.state.ended) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  const wasPlaying = player.value!.state.playing;
  const current = { id: event.pointerId, x: event.clientX, y: event.clientY, held: false, timer: 0 };
  current.timer = window.setTimeout(() => {
    current.held = wasPlaying;
    if (wasPlaying) {
      holding.value = true;
      player.value!.pause();
    }
  }, HOLD);
  touch = current;
}

function up(event: PointerEvent) {
  if (touch?.id !== event.pointerId) return;
  const { x, y, timer, held } = touch;
  touch = null;
  clearTimeout(timer);
  holding.value = false;
  const dx = event.clientX - x;
  const swiped = Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(event.clientY - y);
  if (swiped) {
    if (dx < 0) next();
    else back();
  } else if (held) {
    player.value!.play(false);
  } else if (event.type === "pointerup") {
    hints.value = false;
    const zone = zoneOf(event);
    if (zone === "back") back();
    else if (zone === "next") next();
    else toggle();
  }
}

function key(event: KeyboardEvent) {
  if (!player.value || exporting.value || state.value === "loading" || event.ctrlKey || event.metaKey || event.altKey) return;
  const onButton = event.target instanceof HTMLElement && !!event.target.closest("button, a, [role=slider]");
  if (state.value === "ready") {
    if ([" ", "Enter", "ArrowRight"].includes(event.key) && !onButton) start();
  } else if (event.key === "ArrowRight") {
    if (!player.value.state.ended) next();
  } else if (event.key === "ArrowLeft") {
    back();
  } else if (event.key === " " && !onButton) {
    event.preventDefault();
    if (player.value.state.playing) player.value.pause();
    else player.value.play(false);
  }
}
window.addEventListener("keydown", key);
onBeforeUnmount(() => window.removeEventListener("keydown", key));

async function share() {
  if (canShare) {
    await navigator.share({ url: link, title: title.value }).catch(() => {});
    return;
  }
  await navigator.clipboard.writeText(link).then(() => {
    copied.value = true;
    setTimeout(() => (copied.value = false), 2000);
  }).catch(() => {});
}

function save() {
  player.value!.pause();
  exporting.value = true;
}
</script>

<template>
  <main class="relative grid h-dvh place-items-center overflow-hidden [container-type:size]" :style="{ background }">
    <UEmpty v-if="state === 'failed'" icon="i-lucide-search-x" title="Nothing to watch here" :description="problem" :actions="[{ label: 'Make your own', to: '/' }]" class="m-4 rounded-xl bg-default" />

    <div
      v-show="state !== 'failed'"
      class="grip relative h-[min(100cqh,177.78cqw)] w-[min(100cqw,56.25cqh)] cursor-pointer overflow-hidden sm:rounded-2xl"
      @pointerdown="down"
      @pointerup="up"
      @pointercancel="up"
      @pointermove="move"
      @pointerleave="hovered = null"
      @contextmenu.prevent
    >
      <canvas ref="canvas" width="1080" height="1920" class="size-full" role="img" :aria-label="`${title}, slide ${(player?.state.index ?? 0) + 1} of ${player?.state.count ?? 0}`" />

      <template v-if="state === 'watching' && player && !player.state.ended">
        <!-- What the zones do: for a moment after starting, and as arrows under the mouse. -->
        <Transition enter-from-class="opacity-0" leave-to-class="opacity-0" enter-active-class="transition-opacity duration-300" leave-active-class="transition-opacity duration-500">
          <div v-if="hints" class="pointer-events-none absolute inset-0 grid grid-cols-[3fr_4fr_3fr] text-sm font-semibold text-white" aria-hidden="true">
            <span class="grid place-items-center bg-black/30"><span class="rounded-full bg-black/60 px-3 py-1.5">‹ Back</span></span>
            <span class="grid place-items-center bg-black/15"><span class="rounded-full bg-black/60 px-3 py-1.5">Tap to pause</span></span>
            <span class="grid place-items-center bg-black/30"><span class="rounded-full bg-black/60 px-3 py-1.5">Next ›</span></span>
          </div>
        </Transition>
        <span
          v-if="!hints && (hovered === 'back' || hovered === 'next')"
          class="pointer-events-none absolute top-1/2 grid size-12 -translate-y-1/2 place-items-center rounded-full bg-black/40 text-white"
          :class="hovered === 'back' ? 'start-3' : 'end-3'"
          aria-hidden="true"
        >
          <UIcon :name="hovered === 'back' ? 'i-lucide-chevron-left' : 'i-lucide-chevron-right'" class="size-7" />
        </span>
        <span
          v-if="(!player.state.playing && !holding) || (!hints && hovered === 'pause')"
          class="pointer-events-none absolute top-1/2 left-1/2 grid size-20 -translate-1/2 place-items-center rounded-full bg-black/45 text-white"
          aria-hidden="true"
        >
          <UIcon :name="player.state.playing ? 'i-lucide-pause' : 'i-lucide-play'" class="size-9" :class="!player.state.playing && 'ms-1'" />
        </span>
      </template>

      <div v-if="state === 'loading'" class="absolute inset-0 grid place-items-center bg-black/40" role="status" aria-label="Loading">
        <UIcon name="i-lucide-loader-circle" class="size-12 text-white motion-safe:animate-spin" />
      </div>

      <button v-if="state === 'ready'" type="button" class="absolute inset-0 grid place-items-center bg-black/35 text-white focus-visible:outline-4 focus-visible:-outline-offset-4 focus-visible:outline-primary" @click="start">
        <span class="flex flex-col items-center gap-4">
          <span class="grid size-24 place-items-center rounded-full bg-primary text-inverted shadow-2xl"><UIcon name="i-lucide-play" class="ms-1 size-11" /></span>
          <span class="rounded-full bg-black/60 px-4 py-1.5 font-semibold">Tap to start, with sound</span>
        </span>
      </button>

      <!-- At the end only a row at the bottom, so the last slide stays visible. -->
      <div
        v-if="state === 'watching' && player?.state.ended && !exporting"
        class="absolute inset-x-0 bottom-0 flex flex-wrap items-center justify-center gap-2 bg-linear-to-t from-black/75 via-black/45 to-transparent px-3 pt-20 pb-[max(1rem,env(safe-area-inset-bottom))]"
        @pointerdown.stop
      >
        <UButton label="Watch again" icon="i-lucide-rotate-ccw" @click="player.restart()" />
        <UButton :label="copied ? 'Link copied' : 'Share'" :icon="copied ? 'i-lucide-check' : 'i-lucide-share-2'" color="neutral" variant="solid" @click="share" />
        <UButton label="Save as video" icon="i-lucide-download" color="neutral" variant="solid" @click="save" />
        <UButton label="Make your own" icon="i-lucide-sparkles" color="neutral" variant="ghost" class="text-white hover:bg-white/15" to="/" />
      </div>
    </div>

    <!-- Next to the picture where there is room, over its lower corner on phones. -->
    <div v-if="state === 'watching' && player && !player.state.ended" class="absolute end-3 bottom-3 flex gap-1 rounded-full bg-black/50 p-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] text-white">
      <UButton icon="i-lucide-chevron-left" color="neutral" variant="ghost" class="rounded-full text-white hover:bg-white/20" aria-label="Back" title="Back" @click="back" />
      <UButton :icon="player.state.playing ? 'i-lucide-pause' : 'i-lucide-play'" color="neutral" variant="ghost" class="rounded-full text-white hover:bg-white/20" :aria-label="player.state.playing ? 'Pause' : 'Play'" @click="player.state.playing ? player.pause() : player.play(false)" />
      <UButton icon="i-lucide-chevron-right" color="neutral" variant="ghost" class="rounded-full text-white hover:bg-white/20" aria-label="Next" title="Next" @click="next" />
      <UButton :icon="player.state.volume ? 'i-lucide-volume-2' : 'i-lucide-volume-x'" color="neutral" variant="ghost" class="rounded-full text-white hover:bg-white/20" :aria-label="player.state.volume ? 'Mute' : 'Sound on'" @click="player.setVolume(player.state.volume ? 0 : 1)" />
      <UButton icon="i-lucide-download" color="neutral" variant="ghost" class="rounded-full text-white hover:bg-white/20" aria-label="Save as video" @click="save" />
    </div>
    <ExportMenu v-if="player" v-model:open="exporting" :player="player" />
  </main>
</template>
