<script setup lang="ts">
import { TRANSITION_CHOICES } from "~/engine";

// own is for a single slide, which can also use the transition of the whole wrapped.
const model = defineModel<string>({ required: true });
// current is the transition the slide gets now, shown with "Same as the others".
const { own = false, current = "" } = defineProps<{ own?: boolean; current?: string }>();

const NAMES: Record<string, string> = { ...Object.fromEntries(TRANSITION_CHOICES.flatMap(([, choices]) => choices)), spotlight: "Spotlight show" };

// Selects can't have an empty value.
const SAME = "same";
const items = computed(() => {
  const groups = TRANSITION_CHOICES.map(([label, choices]) => [
    ...(label ? [{ type: "label" as const, label }] : []),
    // Mixes only make sense for several slides.
    ...choices.filter(([value]) => !own || !["mix", "cursed", "surprise"].includes(value)).map(([value, name]) => ({ label: name, value })),
  ]);
  const same = current && NAMES[current] ? `Same as the others (${NAMES[current]})` : "Same as the others";
  return own ? [[{ label: same, value: SAME }], ...groups] : groups;
});
</script>

<template>
  <USelect :model-value="model || SAME" :items="items" class="w-full" @update:model-value="model = $event === SAME ? '' : String($event)" />
</template>
