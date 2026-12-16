<script setup lang="ts">
import { chosenLook, COLOR_KEYS, DESIGN_INFO, FONTS, iconColors, iconTheme, LANGUAGES, lookFor, presetTheme, randomColors, randomTheme, swatchColors, TOGGLE_KEYS, trackFor } from "~/engine";
import type { Theme } from "~/engine";

const { project, player } = useStudio();
const toast = useToast();
const theme = computed(() => project.value.theme);
const info = computed(() => DESIGN_INFO[theme.value.design]!);
const toggles = computed(() => TOGGLE_KEYS.filter(([key]) => info.value.toggles.includes(key)));
const presets = computed(() => Object.entries(info.value.presets).map(([value, { label }]) => ({ value, label })));
const fonts = Object.entries(FONTS).map(([value, { label }]) => ({ value, label }));
const languages = Object.entries(LANGUAGES).map(([value, { label }]) => ({ value, label }));
// All elements at once have no single colors to change.
const hasColors = computed(() => theme.value.element !== "all");

function setTheme(next: Theme) {
  project.value.theme = next;
}

const pickDesign = (design: string) => setTheme({ ...presetTheme(design), ...lookFor(design, theme.value) });
const pickPreset = (preset: string) => setTheme({ ...presetTheme(theme.value.design, preset), ...chosenLook(theme.value), font: theme.value.font });

function surprise() {
  const next = randomTheme(theme.value);
  setTheme({ ...next, ...lookFor(next.design, theme.value) });
  // An own song stays.
  if (project.value.music.source === "track") project.value.music.track = trackFor(theme.value.design);
}

async function matchPhoto(event: Event) {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  target.value = "";
  if (!file) return;
  const url = URL.createObjectURL(file);
  try {
    const colors = await iconColors(url);
    if (colors) setTheme(iconTheme(theme.value, colors));
    else toast.add({ title: "This picture has no strong colors to use", color: "warning" });
  } catch {
    toast.add({ title: "This file is not a picture this browser can open", color: "error" });
  } finally {
    URL.revokeObjectURL(url);
  }
}

// Show the change into the slide that is open, or into the second one.
function showTransition() {
  const { slides } = player.renderer;
  const at = Math.max(player.state.index, 1);
  setTimeout(() => slides[at] && player.showTransition(slides[at].id), 50);
}
</script>

<template>
  <div class="space-y-5">
    <div class="grid grid-cols-2 gap-2">
      <UButton label="Surprise me" icon="i-lucide-dices" color="primary" variant="subtle" block @click="surprise" />
      <UButton label="Random colors" icon="i-lucide-palette" color="neutral" variant="soft" block @click="setTheme(randomColors(theme))" />
    </div>

    <fieldset>
      <legend class="mb-2 text-sm font-medium">Design</legend>
      <div class="grid grid-cols-2 gap-2">
        <button
          v-for="(design, key) in DESIGN_INFO"
          :key="key"
          type="button"
          class="rounded-lg border p-2 text-start text-sm font-semibold hover:bg-elevated focus-visible:outline-2 focus-visible:outline-primary"
          :class="key === theme.design ? 'border-primary bg-elevated' : 'border-default'"
          :aria-pressed="key === theme.design"
          @click="key !== theme.design && pickDesign(String(key))"
        >
          <span class="mb-1.5 flex h-5 overflow-hidden rounded">
            <span v-for="(color, i) in swatchColors(String(key), theme)" :key="i" class="flex-1" :style="{ background: color }" />
          </span>
          {{ design.label }}
        </button>
      </div>
    </fieldset>

    <UFormField label="Colors">
      <USelect :model-value="theme.preset" :items="presets" class="w-full" @update:model-value="pickPreset(String($event))" />
    </UFormField>
    <div v-if="hasColors" class="grid grid-cols-2 gap-2">
      <UPopover v-for="[key, label] in COLOR_KEYS" :key="key">
        <UButton color="neutral" variant="soft" size="sm" :aria-label="`${label}: ${theme[key]}`">
          <span class="size-4 rounded-full border border-white/25" :style="{ background: String(theme[key]) }" />
          {{ label }}
        </UButton>
        <template #content>
          <UColorPicker :model-value="String(theme[key])" class="p-2" @update:model-value="theme[key] = $event!" />
        </template>
      </UPopover>
    </div>
    <label class="flex w-fit cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-sm font-medium text-muted hover:bg-elevated hover:text-highlighted focus-within:outline-2 focus-within:outline-primary">
      <UIcon name="i-lucide-pipette" class="size-4" /> Take the colors of a picture
      <input type="file" accept="image/*" class="sr-only" @change="matchPhoto">
    </label>

    <UFormField v-if="!info.fixedFont" label="Font">
      <USelect v-model="theme.font" :items="fonts" class="w-full" />
    </UFormField>
    <div v-if="toggles.length" class="space-y-2">
      <USwitch v-for="[key, label] in toggles" :key="key" :model-value="!!theme[key]" :label="label" @update:model-value="theme[key] = $event" />
    </div>
    <UFormField label="Cover picture">
      <USelect v-model="theme.logo" :items="[{ value: 'design', label: 'Matching the design' }, { value: 'square', label: 'Rounded square' }, { value: 'whole', label: 'Whole picture, nothing cut off' }]" class="w-full" />
    </UFormField>
    <UFormField label="Round pictures">
      <USelect v-model="theme.pictures" :items="[{ value: 'design', label: 'Round' }, { value: 'square', label: 'Squares with round corners' }]" class="w-full" />
    </UFormField>

    <USeparator />

    <UFormField label="Seconds per slide" :hint="String(project.seconds)">
      <USlider v-model="project.seconds" :min="3" :max="15" class="py-2" />
    </UFormField>
    <UFormField label="Transitions">
      <TransitionSelect v-model="theme.transition" @update:model-value="showTransition" />
    </UFormField>
    <UFormField label="Transition speed" :hint="`${project.transitionSpeed}×`">
      <USlider v-model="project.transitionSpeed" :min="0.5" :max="2" :step="0.1" class="py-2" />
    </UFormField>
    <UFormField label="Language" help="For the texts that the designs write themselves. Yours stay as they are.">
      <USelect v-model="project.language" :items="languages" class="w-full" />
    </UFormField>
  </div>
</template>
