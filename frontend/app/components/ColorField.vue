<script setup lang="ts">
import { COLOR_KEYS } from "~/engine";

// The color is one of the theme, which changes with the design, or an own one.
const model = defineModel<string | undefined>({ required: true });
const { label, none = false } = defineProps<{ label: string; none?: boolean }>();

const { project } = useStudio();
const own = computed(() => (model.value?.startsWith("#") ? model.value : ""));
const ring = "outline-2 outline-offset-2 outline-primary";
</script>

<template>
  <div class="flex flex-wrap items-center gap-2" role="group" :aria-label="label">
    <button
      v-if="none"
      type="button"
      class="grid size-6 place-items-center rounded-full border border-accented text-muted"
      :class="!model && ring"
      :aria-pressed="!model"
      aria-label="None"
      title="None"
      @click="model = undefined"
    >
      <UIcon name="i-lucide-ban" class="size-4" />
    </button>
    <button
      v-for="[key, name] in COLOR_KEYS"
      :key="key"
      type="button"
      class="size-6 rounded-full border border-black/15 dark:border-white/25"
      :class="model === key && ring"
      :style="{ background: String(project.theme[key]) }"
      :aria-pressed="model === key"
      :aria-label="name"
      :title="name"
      @click="model = key"
    />
    <UPopover>
      <button
        type="button"
        class="size-6 rounded-full border border-black/15 dark:border-white/25"
        :class="own && ring"
        :style="{ background: own || 'conic-gradient(#ff5d5d, #ffd23f, #4de38a, #4fc3ff, #b98cff, #ff5d5d)' }"
        aria-label="Own color"
        title="Own color"
      />
      <template #content>
        <ColorPick :model-value="own || '#ffffff'" @update:model-value="model = $event" />
      </template>
    </UPopover>
  </div>
</template>
