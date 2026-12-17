<script setup lang="ts">
import { contentBox, H, W } from "~/engine";
import type { Block, Slide } from "~/engine";

// Lies over the preview of a free canvas and makes its blocks movable. The preview itself draws them.
const { slide } = defineProps<{ slide: Slide }>();

const { player, project, block: selected } = useStudio();
const root = useTemplateRef("root");
const blocks = computed<Block[]>(() => slide.data.blocks);
// The content area depends on the design. theme is read so that a change of it is noticed.
const box = computed(() => (project.value.theme.design, player.renderer.slides.length, player.state.duration, contentBox(player.renderer)));
const guides = reactive({ x: false, y: false });

const percent = (value: number) => `${value * 100}%`;
const styleOf = (b: Block) => ({
  left: percent((box.value.x + (b.x - b.w / 2) * box.value.w) / W),
  top: percent((box.value.y + (b.y - b.h / 2) * box.value.h) / H),
  width: percent((b.w * box.value.w) / W),
  height: percent((b.h * box.value.h) / H),
  transform: `rotate(${b.rotate ?? 0}deg)`,
});

const CORNERS = [[-1, -1], [1, -1], [-1, 1], [1, 1]] as const;
const SNAP = 0.015;
const clamp = (v: number, low: number, high: number) => Math.min(Math.max(v, low), high);

type Action = { kind: "move" } | { kind: "turn" } | { kind: "size"; sx: number; sy: number };
let drag: { id: number; action: Action; block: Block; x: number; y: number; from: Block; moved: boolean } | null = null;

// scale is how many pixels of the screen one of the picture has.
const scale = () => root.value!.getBoundingClientRect().width / W;

function down(event: PointerEvent, b: Block, action: Action) {
  if (event.button !== 0 || drag) return;
  event.stopPropagation();
  selected.value = b.id;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  drag = { id: event.pointerId, action, block: b, x: event.clientX, y: event.clientY, from: { ...b }, moved: false };
}

function move(event: PointerEvent) {
  if (!drag || event.pointerId !== drag.id) return;
  const { action, block: b, from } = drag;
  const dx = (event.clientX - drag.x) / scale();
  const dy = (event.clientY - drag.y) / scale();
  // A tap only selects.
  if (!drag.moved && Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 4) return;
  drag.moved = true;
  const { w, h } = box.value;

  if (action.kind === "move") {
    const snap = (value: number) => (!event.altKey && Math.abs(value - 0.5) < SNAP ? 0.5 : value);
    b.x = clamp(snap(from.x + dx / w), 0, 1);
    b.y = clamp(snap(from.y + dy / h), 0, 1);
    guides.x = b.x === 0.5;
    guides.y = b.y === 0.5;
    return;
  }
  if (action.kind === "turn") {
    const area = root.value!.getBoundingClientRect();
    const cx = area.left + (box.value.x + from.x * w) * scale();
    const cy = area.top + (box.value.y + from.y * h) * scale();
    // The handle is above the block, where the angle is zero.
    const angle = (Math.atan2(event.clientY - cy, event.clientX - cx) * 180) / Math.PI + 90;
    const turned = ((angle + 540) % 360) - 180;
    const straight = Math.round(turned / 45) * 45;
    b.rotate = Math.round(!event.altKey && Math.abs(turned - straight) < 4 ? straight : turned);
    return;
  }
  // The opposite corner stays where it is, also when the block is turned.
  const angle = ((from.rotate ?? 0) * Math.PI) / 180;
  const localX = dx * Math.cos(angle) + dy * Math.sin(angle);
  const localY = -dx * Math.sin(angle) + dy * Math.cos(angle);
  let width = Math.max(from.w * w + action.sx * localX, 40);
  let height = Math.max(from.h * h + action.sy * localY, 30);
  if (from.type === "emoji" || event.shiftKey) {
    const grow = Math.max(width / (from.w * w), height / (from.h * h));
    width = from.w * w * grow;
    height = from.h * h * grow;
  }
  width = Math.min(width, 2 * w);
  height = Math.min(height, 2 * h);
  const shiftX = (action.sx * (width - from.w * w)) / 2;
  const shiftY = (action.sy * (height - from.h * h)) / 2;
  b.w = width / w;
  b.h = height / h;
  b.x = from.x + (shiftX * Math.cos(angle) - shiftY * Math.sin(angle)) / w;
  b.y = from.y + (shiftX * Math.sin(angle) + shiftY * Math.cos(angle)) / h;
}

function up(event: PointerEvent) {
  if (drag?.id !== event.pointerId) return;
  drag = null;
  guides.x = guides.y = false;
}

const KEYS: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };

function key(event: KeyboardEvent, b: Block) {
  const by = KEYS[event.key];
  if (by) {
    event.preventDefault();
    event.stopPropagation();
    const step = event.shiftKey ? 0.002 : 0.015;
    b.x = clamp(b.x + by[0] * step, 0, 1);
    b.y = clamp(b.y + by[1] * step, 0, 1);
  } else if (event.key === "Delete" || event.key === "Backspace") {
    event.preventDefault();
    blocks.value.splice(blocks.value.indexOf(b), 1);
    selected.value = "";
  } else if (event.key === "Escape") {
    selected.value = "";
  }
}
</script>

<template>
  <div ref="root" class="absolute inset-0 overflow-hidden" @pointerdown.self="selected = ''">
    <div v-if="guides.x" class="absolute inset-y-0 w-px bg-primary" :style="{ left: percent((box.x + box.w / 2) / W) }" />
    <div v-if="guides.y" class="absolute inset-x-0 h-px bg-primary" :style="{ top: percent((box.y + box.h / 2) / H) }" />
    <div v-for="b in blocks" :key="b.id" class="absolute" :class="b.id === selected && 'z-10'" :style="styleOf(b)">
      <button
        type="button"
        class="grip absolute inset-0 rounded-sm outline-2 outline-dashed hover:outline-white/70 focus-visible:outline-primary"
        :class="b.id === selected ? 'outline-primary' : 'outline-white/25'"
        :aria-label="`${b.type === 'text' ? b.text : b.type}. Use the arrow keys to move it, Delete to remove it.`"
        @pointerdown="down($event, b, { kind: 'move' })"
        @pointermove="move"
        @pointerup="up"
        @lostpointercapture="up"
        @focus="selected = b.id"
        @keydown="key($event, b)"
      />
      <template v-if="b.id === selected">
        <span
          v-for="[sx, sy] in CORNERS"
          :key="`${sx}${sy}`"
          class="grip absolute size-4 -translate-1/2 rounded-full border-2 border-primary bg-default after:absolute after:-inset-2.5"
          :class="sx === sy ? 'cursor-nwse-resize' : 'cursor-nesw-resize'"
          :style="{ left: sx < 0 ? 0 : '100%', top: sy < 0 ? 0 : '100%' }"
          @pointerdown="down($event, b, { kind: 'size', sx, sy })"
          @pointermove="move"
          @pointerup="up"
          @lostpointercapture="up"
        />
        <span
          class="grip absolute -top-7 left-1/2 grid size-5 -translate-x-1/2 place-items-center rounded-full bg-primary text-inverted after:absolute after:-inset-2"
          title="Turn"
          @pointerdown="down($event, b, { kind: 'turn' })"
          @pointermove="move"
          @pointerup="up"
          @lostpointercapture="up"
        ><UIcon name="i-lucide-rotate-cw" class="size-3" /></span>
      </template>
    </div>
  </div>
</template>
