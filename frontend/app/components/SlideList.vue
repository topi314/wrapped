<script setup lang="ts">
import { LAYOUTS, makeSlide, MAX_SLIDES, newSlideID, slideName } from "~/engine";
import type { Slide } from "~/engine";

const { project, player, thumbs, selected, select } = useStudio();
const list = useTemplateRef("list");
const adding = ref(false);
const announcement = ref("");
const slides = computed(() => project.value.slides);
const current = computed(() => player.renderer.slides[player.state.index]?.id);

const announce = (text: string) => {
  announcement.value = "";
  setTimeout(() => (announcement.value = text), 100);
};

// Dragging: the row stays in its place and a line shows where it will go.
const dragged = ref("");
const marker = ref<number | null>(null);
let pointer = 0;
let lastY = 0;
let frame = 0;

function grab(event: PointerEvent, slide: Slide) {
  if (event.button !== 0 || dragged.value) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  pointer = event.pointerId;
  dragged.value = slide.id;
  lastY = event.clientY;
  document.documentElement.classList.add("is-dragging");
  frame = requestAnimationFrame(scroll);
}

function target() {
  const rows = [...list.value!.querySelectorAll<HTMLElement>("li")];
  const at = rows.findIndex((row) => {
    const { top, height } = row.getBoundingClientRect();
    return lastY < top + height / 2;
  });
  return at < 0 ? rows.length : at;
}

function drag(event: PointerEvent) {
  if (!dragged.value || event.pointerId !== pointer) return;
  lastY = event.clientY;
  const from = slides.value.findIndex((s) => s.id === dragged.value);
  const to = target();
  // No line where nothing would change.
  marker.value = to === from || to === from + 1 ? null : to;
}

// scroll moves the list while the pointer is near one of its ends.
function scroll() {
  if (!dragged.value) return;
  const { top, bottom } = list.value!.getBoundingClientRect();
  const zone = 60;
  const by = lastY < top + zone ? lastY - top - zone : lastY > bottom - zone ? lastY - bottom + zone : 0;
  list.value!.scrollTop += Math.max(-14, Math.min(by / 4, 14));
  frame = requestAnimationFrame(scroll);
}

function drop(event: PointerEvent) {
  if (!dragged.value || event.pointerId !== pointer) return;
  if (event.type === "pointerup" && marker.value !== null) {
    const from = slides.value.findIndex((s) => s.id === dragged.value);
    moveTo(from, marker.value > from ? marker.value - 1 : marker.value);
  }
  endDrag();
}

function endDrag() {
  cancelAnimationFrame(frame);
  dragged.value = "";
  marker.value = null;
  document.documentElement.classList.remove("is-dragging");
}
onBeforeUnmount(endDrag);

function moveTo(from: number, to: number) {
  if (to < 0 || to >= slides.value.length || from === to) return;
  const [slide] = project.value.slides.splice(from, 1);
  project.value.slides.splice(to, 0, slide!);
  announce(`${slideName(slide!)} is now slide ${to + 1} of ${slides.value.length}`);
}

function key(event: KeyboardEvent, i: number) {
  if (event.key === "Escape") {
    endDrag();
  } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
    event.preventDefault();
    event.stopPropagation();
    const handle = event.currentTarget as HTMLElement;
    moveTo(i, i + (event.key === "ArrowUp" ? -1 : 1));
    void nextTick(() => {
      handle.focus({ preventScroll: true });
      handle.closest("li")?.scrollIntoView({ block: "nearest" });
    });
  }
}

function insert(slide: Slide) {
  const at = slides.value.findIndex((s) => s.id === selected.value?.id);
  project.value.slides.splice(at < 0 ? slides.value.length : at + 1, 0, slide);
  adding.value = false;
  void nextTick(() => {
    select(slide.id);
    list.value?.querySelector(`[data-id="${slide.id}"]`)?.scrollIntoView({ block: "nearest" });
  });
}

const duplicate = (slide: Slide) => insert({ ...JSON.parse(JSON.stringify(slide)), id: newSlideID() });

function remove(i: number) {
  const [gone] = project.value.slides.splice(i, 1);
  const next = slides.value[Math.min(i, slides.value.length - 1)];
  if (gone!.id === selected.value?.id || !selected.value) select(next?.id ?? "");
  announce(`${slideName(gone!)} was removed. Undo brings it back.`);
}

const menu = (slide: Slide, i: number) => [
  [
    { label: "Duplicate", icon: "i-lucide-copy", disabled: slides.value.length >= MAX_SLIDES, onSelect: () => duplicate(slide) },
    { label: slide.hidden ? "Show" : "Hide", icon: slide.hidden ? "i-lucide-eye" : "i-lucide-eye-off", onSelect: () => (slide.hidden = !slide.hidden) },
    { label: "Move up", icon: "i-lucide-arrow-up", disabled: i === 0, onSelect: () => moveTo(i, i - 1) },
    { label: "Move down", icon: "i-lucide-arrow-down", disabled: i === slides.value.length - 1, onSelect: () => moveTo(i, i + 1) },
  ],
  [{ label: "Delete", icon: "i-lucide-trash-2", color: "error" as const, onSelect: () => remove(i) }],
];
</script>

<template>
  <div class="flex h-full min-h-0 flex-col">
    <ol ref="list" class="scroll-list relative min-h-0 flex-1 space-y-1 p-2">
      <li
        v-for="(slide, i) in slides"
        :key="slide.id"
        :data-id="slide.id"
        class="relative flex items-center gap-2 rounded-lg p-1.5 hover:bg-elevated has-[.handle:focus-visible]:outline-2 has-[.handle:focus-visible]:outline-primary"
        :class="[slide.id === selected?.id && 'bg-elevated', slide.hidden && 'opacity-50', slide.id === dragged && 'opacity-40']"
      >
        <span v-if="marker === i" class="pointer-events-none absolute inset-x-1 -top-1 h-1 rounded-full bg-primary" />
        <span v-if="marker === slides.length && i === slides.length - 1" class="pointer-events-none absolute inset-x-1 -bottom-1 h-1 rounded-full bg-primary" />
        <button
          type="button"
          class="handle grip -me-1 self-stretch px-0.5 text-dimmed outline-none hover:text-highlighted focus-visible:text-highlighted"
          :aria-label="`Move ${slideName(slide)}. Use the arrow keys.`"
          @pointerdown="grab($event, slide)"
          @pointermove="drag"
          @pointerup="drop"
          @lostpointercapture="drop"
          @keydown="key($event, i)"
        >
          <UIcon name="i-lucide-grip-vertical" class="size-4" />
        </button>
        <button type="button" class="flex min-w-0 flex-1 items-center gap-3 rounded-md text-start focus-visible:outline-2 focus-visible:outline-primary" :aria-current="slide.id === selected?.id" @click="select(slide.id)">
          <canvas :ref="(el) => thumbs.attach(slide.id, el as HTMLCanvasElement | null)" width="108" height="192" class="h-20 w-[45px] shrink-0 rounded bg-accented" :class="slide.id === current && 'outline-2 outline-primary'" />
          <span class="min-w-0">
            <span class="line-clamp-2 text-sm font-semibold break-words">{{ slideName(slide) }}</span>
            <span class="flex items-center gap-1 text-xs text-muted">
              <UIcon :name="slide.hidden ? 'i-lucide-eye-off' : LAYOUTS[slide.layout]!.icon" class="size-3.5" />
              {{ slide.hidden ? "Hidden" : LAYOUTS[slide.layout]!.label }}
            </span>
          </span>
        </button>
        <UDropdownMenu :items="menu(slide, i)">
          <UButton icon="i-lucide-ellipsis-vertical" color="neutral" variant="ghost" size="xs" :aria-label="`More for ${slideName(slide)}`" />
        </UDropdownMenu>
      </li>
    </ol>
    <div class="border-t border-default p-2">
      <UModal v-model:open="adding" title="Add a slide" description="Pick a layout. Every design can show all of them." :ui="{ content: 'max-w-2xl' }">
        <UButton label="Add slide" icon="i-lucide-plus" block :disabled="slides.length >= MAX_SLIDES" />
        <template #body>
          <ul class="grid gap-2 sm:grid-cols-2">
            <li v-for="(layout, name) in LAYOUTS" :key="name">
              <button
                type="button"
                class="flex size-full items-start gap-3 rounded-lg border border-default p-3 text-start hover:border-primary hover:bg-elevated focus-visible:outline-2 focus-visible:outline-primary"
                @click="insert(makeSlide(String(name)))"
              >
                <UIcon :name="layout.icon" class="mt-0.5 size-6 shrink-0 text-primary" />
                <span><span class="block font-semibold">{{ layout.label }}</span><span class="text-sm text-muted">{{ layout.help }}</span></span>
              </button>
            </li>
          </ul>
        </template>
      </UModal>
    </div>
    <div class="sr-only" aria-live="polite">{{ announcement }}</div>
  </div>
</template>
