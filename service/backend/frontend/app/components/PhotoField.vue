<script setup lang="ts">
import type { Ref as Asset } from "~/engine";

const model = defineModel<Asset>({ required: true });
const { label = "Picture", small = false } = defineProps<{ label?: string; small?: boolean }>();

const { player, pickPhoto } = useStudio();
const input = useTemplateRef("input");
const url = ref<string | null>(null);

watch(model, async (id) => {
  url.value = null;
  if (!id) return;
  await player.assets.load(id);
  if (model.value === id) url.value = player.assets.resolve(id);
}, { immediate: true });

async function pick(event: Event) {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  target.value = "";
  if (!file) return;
  const id = await pickPhoto(file);
  if (id) model.value = id;
}

async function drop(event: DragEvent) {
  const file = [...(event.dataTransfer?.files ?? [])].find((f) => f.type.startsWith("image/"));
  const id = file && (await pickPhoto(file));
  if (id) model.value = id;
}
</script>

<template>
  <div class="relative shrink-0" :class="small ? 'size-8' : 'size-20'">
    <button
      type="button"
      class="grid size-full place-items-center overflow-hidden rounded-md border border-dashed border-accented bg-elevated text-muted hover:border-primary hover:text-primary focus-visible:outline-2 focus-visible:outline-primary"
      :class="model && 'border-solid'"
      :aria-label="model ? `Change ${label.toLowerCase()}` : `Add ${label.toLowerCase()}`"
      @click="input?.click()"
      @dragover.prevent
      @drop.prevent="drop"
    >
      <img v-if="url" :src="url" alt="" class="size-full object-cover">
      <UIcon v-else name="i-lucide-image-plus" :class="small ? 'size-4' : 'size-6'" />
    </button>
    <UButton
      v-if="model"
      icon="i-lucide-x"
      color="neutral"
      variant="solid"
      size="xs"
      class="absolute -end-1.5 -top-1.5 rounded-full p-0.5"
      :aria-label="`Remove ${label.toLowerCase()}`"
      @click="model = null"
    />
    <input ref="input" type="file" accept="image/*" class="hidden" tabindex="-1" @change="pick">
  </div>
</template>
