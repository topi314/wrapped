<script setup lang="ts">
import { chosenLook, COLOR_KEYS, DESIGN_INFO, FONTS, iconColors, iconTheme, isMix, LANGUAGES, lookFor, newSeed, presetTheme, randomColors, randomTheme, swatchColors, TOGGLE_KEYS, trackFor } from "~/engine";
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

// The look is what people change by hand: colors, font and effects. generated is the last one a button made, like
// Random colors, so rolling again doesn't ask every time.
const LOOK = [...COLOR_KEYS.map(([key]) => key), "font", ...TOGGLE_KEYS.map(([key]) => key)];
const lookOf = (t: Theme) => JSON.stringify(LOOK.map((key) => t[key]));
const generated = ref("");
const original = computed(() => presetTheme(theme.value.design, theme.value.preset));
const handMade = computed(() => {
  const look = lookOf(theme.value);
  return look !== lookOf(original.value) && look !== generated.value;
});
const isOriginal = computed(() => JSON.stringify(theme.value) === JSON.stringify(original.value));

// replace changes the look. When that throws away changes made by hand, it asks first.
const pending = ref<(() => void) | null>(null);
function replace(change: () => void) {
  const run = () => {
    change();
    generated.value = lookOf(theme.value);
  };
  if (handMade.value) pending.value = run;
  else run();
}
function confirmReplace() {
  pending.value?.();
  pending.value = null;
}

const pickDesign = (design: string) => replace(() => setTheme({ ...presetTheme(design), ...lookFor(design, theme.value) }));
const pickPreset = (preset: string) => replace(() => setTheme({ ...presetTheme(theme.value.design, preset), ...chosenLook(theme.value), font: theme.value.font }));
const rollColors = () => replace(() => setTheme(randomColors(theme.value)));
const reset = () => replace(() => setTheme(presetTheme(theme.value.design, theme.value.preset)));

function surprise() {
  replace(() => {
    const next = randomTheme(theme.value);
    setTheme({ ...next, ...lookFor(next.design, theme.value) });
    // An own song stays.
    if (project.value.music.source === "track") project.value.music.track = trackFor(theme.value.design);
  });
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

// shuffle gives the mix another order, and shows the new transition into the open slide.
function shuffle() {
  project.value.seed = newSeed();
  showTransition();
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
    <div class="grid grid-cols-[1fr_1fr_auto] gap-2">
      <UButton label="Surprise me" icon="i-lucide-dices" color="primary" variant="subtle" block @click="surprise" />
      <UButton label="Random colors" icon="i-lucide-palette" color="neutral" variant="soft" block @click="rollColors" />
      <UButton icon="i-lucide-rotate-ccw" color="neutral" variant="soft" aria-label="Reset the design" title="Back to the colors, font and effects of the preset" :disabled="isOriginal" @click="reset" />
    </div>
    <UModal
      :open="!!pending"
      title="Replace your own colors?"
      description="The colors, font or effects you changed yourself are replaced. Undo still brings them back."
      @update:open="pending = null"
    >
      <template #footer>
        <UButton label="Keep mine" color="neutral" variant="soft" @click="pending = null" />
        <UButton label="Replace" color="error" @click="confirmReplace" />
      </template>
    </UModal>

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
          <span class="size-4 rounded-full border border-black/15 dark:border-white/25" :style="{ background: String(theme[key]) }" />
          {{ label }}
        </UButton>
        <template #content>
          <ColorPick :model-value="String(theme[key])" @update:model-value="theme[key] = $event" />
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
    <UFormField label="Transitions" :help="isMix(theme.transition) ? 'Every wrapped mixes them in its own order.' : undefined">
      <div class="flex gap-2">
        <TransitionSelect v-model="theme.transition" class="min-w-0 flex-1" @update:model-value="showTransition" />
        <UButton v-if="isMix(theme.transition)" icon="i-lucide-shuffle" color="neutral" variant="soft" aria-label="Shuffle the order of the transitions" title="Shuffle the order" @click="shuffle" />
      </div>
    </UFormField>
    <UFormField label="Transition speed" :hint="`${project.transitionSpeed}×`">
      <USlider v-model="project.transitionSpeed" :min="0.5" :max="2" :step="0.1" class="py-2" />
    </UFormField>
    <UFormField label="Language" help="For the texts that the designs write themselves. Yours stay as they are.">
      <USelect v-model="project.language" :items="languages" class="w-full" />
    </UFormField>
  </div>
</template>
