<script setup lang="ts">
import { TRANSITION_CHOICES } from "~/engine";

// own is for a single slide, which can also use the transition of the whole wrapped.
const model = defineModel<string>({ required: true });
const { own = false } = defineProps<{ own?: boolean }>();

// Selects can't have an empty value.
const SAME = "same";
const items = computed(() => {
  const groups = TRANSITION_CHOICES.map(([label, choices]) => [
    ...(label ? [{ type: "label" as const, label }] : []),
    // Mixes only make sense for several slides.
    ...choices.filter(([value]) => !own || !["mix", "cursed", "surprise"].includes(value)).map(([value, name]) => ({ label: name, value })),
  ]);
  return own ? [[{ label: "Same as the others", value: SAME }], ...groups] : groups;
});
</script>

<template>
  <USelect :model-value="model || SAME" :items="items" class="w-full" @update:model-value="model = $event === SAME ? '' : String($event)" />
</template>
