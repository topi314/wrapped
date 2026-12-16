<script setup lang="ts">
import type { Block, Slide } from "~/engine";

const { slide, max } = defineProps<{ slide: Slide; max: number }>();

const { block: selected, pickPhoto } = useStudio();
const blocks = computed<Block[]>(() => slide.data.blocks);
const block = computed(() => blocks.value.find((b) => b.id === selected.value));
const photoInput = useTemplateRef("photoInput");

const ICONS = { text: "i-lucide-type", image: "i-lucide-image", emoji: "i-lucide-smile", shape: "i-lucide-shapes" };
const EMOJIS = ["🎉", "🏆", "❤️", "🔥", "✨", "😂", "🎂", "🍕", "☕", "✈️", "🎵", "📚", "🎮", "⚽", "🐱", "🌈"];
const SHAPES = { rect: "Rectangle", pill: "Pill", circle: "Circle", star: "Star", heart: "Heart" };
// "design" isn't one of the ways in extra.js, so the design decides.
const ENTER = { design: "Like the design", fade: "Fade in", pop: "Pop up", left: "From the left", right: "From the right", spin: "Spin", none: "Already there" };
const toItems = (options: Record<string, string>) => Object.entries(options).map(([value, label]) => ({ value, label }));

const STARTS: Record<Block["type"], Partial<Block>> = {
  text: { text: "New text", w: 0.8, h: 0.15, size: 90, color: "text", align: "center" },
  image: { w: 0.6, h: 0.35, image: null },
  emoji: { text: "✨", w: 0.3, h: 0.18 },
  shape: { shape: "circle", w: 0.4, h: 0.23, color: "blobA" },
};

function add(type: Block["type"], more: Partial<Block> = {}) {
  const id = crypto.randomUUID().slice(0, 8);
  // A little off, so several new ones don't hide each other.
  const off = (blocks.value.length % 5) * 0.03;
  slide.data.blocks.push({ id, type, x: 0.5, y: 0.4 + off, rotate: 0, opacity: 1, enter: "design", ...STARTS[type], ...more });
  selected.value = id;
}

async function addPhoto(event: Event) {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  target.value = "";
  const image = file && (await pickPhoto(file));
  if (image) add("image", { image });
}

function order(by: number) {
  const i = blocks.value.indexOf(block.value!);
  const to = Math.max(0, Math.min(i + by, blocks.value.length - 1));
  const [moved] = slide.data.blocks.splice(i, 1);
  slide.data.blocks.splice(to, 0, moved);
}

function duplicate() {
  const id = crypto.randomUUID().slice(0, 8);
  const { x, y, ...rest } = block.value!;
  slide.data.blocks.push({ ...rest, id, x: x + 0.04, y: y + 0.03 });
  selected.value = id;
}

function remove() {
  slide.data.blocks.splice(blocks.value.indexOf(block.value!), 1);
  selected.value = "";
}

const nameOf = (b: Block) => b.type === "text" || b.type === "emoji" ? b.text?.split("\n")[0] || "Empty" : b.type === "image" ? "Picture" : SHAPES[b.shape as keyof typeof SHAPES];
const percent = (value: number) => `${Math.round(value * 100)}%`;
</script>

<template>
  <div class="space-y-4">
    <div v-if="blocks.length < max" class="grid grid-cols-4 gap-2">
      <UButton label="Text" icon="i-lucide-type" color="neutral" variant="soft" class="flex-col" @click="add('text')" />
      <UButton label="Picture" icon="i-lucide-image" color="neutral" variant="soft" class="flex-col" @click="photoInput?.click()" />
      <UButton label="Emoji" icon="i-lucide-smile" color="neutral" variant="soft" class="flex-col" @click="add('emoji')" />
      <UButton label="Shape" icon="i-lucide-shapes" color="neutral" variant="soft" class="flex-col" @click="add('shape')" />
      <input ref="photoInput" type="file" accept="image/*" class="hidden" tabindex="-1" @change="addPhoto">
    </div>

    <ul class="flex flex-wrap gap-1.5" aria-label="Blocks, from back to front">
      <li v-for="b in blocks" :key="b.id">
        <UButton
          :label="nameOf(b)"
          :icon="ICONS[b.type]"
          size="xs"
          :color="b.id === selected ? 'primary' : 'neutral'"
          :variant="b.id === selected ? 'solid' : 'outline'"
          class="max-w-36"
          :aria-pressed="b.id === selected"
          @click="selected = b.id === selected ? '' : b.id"
        />
      </li>
    </ul>

    <div v-if="block" class="space-y-4 rounded-lg bg-elevated p-3">
      <UFormField v-if="block.type === 'text'" label="Text">
        <UTextarea v-model="block.text" :rows="2" autoresize :maxlength="600" class="w-full" />
      </UFormField>
      <UFormField v-if="block.type === 'emoji'" label="Emoji">
        <UInput v-model="block.text" :maxlength="16" class="w-full" />
        <div class="mt-2 flex flex-wrap gap-1">
          <button v-for="emoji in EMOJIS" :key="emoji" type="button" class="rounded-md p-1 text-xl hover:bg-accented" @click="block.text = emoji">{{ emoji }}</button>
        </div>
      </UFormField>
      <div v-if="block.type === 'image'" class="flex items-center gap-4">
        <PhotoField v-model="block.image!" />
        <USwitch v-model="block.round" label="Round" />
      </div>
      <UFormField v-if="block.type === 'shape'" label="Shape">
        <USelect v-model="block.shape" :items="toItems(SHAPES)" class="w-full" />
      </UFormField>
      <UFormField v-if="block.type === 'text' || block.type === 'shape'" label="Color">
        <ColorField v-model="block.color" label="Color" />
      </UFormField>
      <template v-if="block.type === 'text'">
        <UFormField label="Background">
          <ColorField v-model="block.surface" label="Background" none />
        </UFormField>
        <UFormField label="Letter size" :hint="String(block.size)" help="Gets smaller by itself when the text doesn't fit.">
          <USlider :model-value="block.size ?? 80" @update:model-value="block.size = Number($event)" :min="24" :max="400" :step="2" class="py-2" />
        </UFormField>
        <UFormField label="Align">
          <UTabs
            v-model="block.align"
            :content="false"
            size="xs"
            color="neutral"
            :items="[{ value: 'left', icon: 'i-lucide-align-left' }, { value: 'center', icon: 'i-lucide-align-center' }, { value: 'right', icon: 'i-lucide-align-right' }]"
          />
        </UFormField>
      </template>
      <div class="grid grid-cols-2 gap-3">
        <UFormField label="Turn" :hint="`${Math.round(block.rotate ?? 0)}°`">
          <USlider :model-value="block.rotate ?? 0" @update:model-value="block.rotate = Number($event)" :min="-180" :max="180" class="py-2" />
        </UFormField>
        <UFormField label="Visible" :hint="percent(block.opacity ?? 1)">
          <USlider :model-value="block.opacity ?? 1" @update:model-value="block.opacity = Number($event)" :min="0.1" :max="1" :step="0.05" class="py-2" />
        </UFormField>
        <UFormField label="Comes in">
          <USelect v-model="block.enter" :items="toItems(ENTER)" class="w-full" />
        </UFormField>
        <UFormField label="After" hint="seconds">
          <UInput
            type="number"
            :min="0"
            :max="20"
            :step="0.1"
            :model-value="block.delay"
            placeholder="One by one"
            class="w-full"
            @update:model-value="block.delay = String($event ?? '') === '' ? undefined : Math.max(Number($event), 0)"
          />
        </UFormField>
      </div>
      <div class="flex gap-1">
        <UButton icon="i-lucide-bring-to-front" color="neutral" variant="ghost" aria-label="Further to the front" title="Further to the front" @click="order(1)" />
        <UButton icon="i-lucide-send-to-back" color="neutral" variant="ghost" aria-label="Further to the back" title="Further to the back" @click="order(-1)" />
        <UButton v-if="blocks.length < max" icon="i-lucide-copy" color="neutral" variant="ghost" aria-label="Duplicate" title="Duplicate" @click="duplicate" />
        <UButton icon="i-lucide-trash-2" color="error" variant="ghost" class="ms-auto" aria-label="Remove" title="Remove" @click="remove" />
      </div>
    </div>
    <p v-else class="text-sm text-muted">Tap a block in the preview to move or change it.</p>
  </div>
</template>
