<script setup lang="ts">
import { HEADER_PHOTO, LAYOUTS } from "~/engine";
import type { Field, Slide } from "~/engine";

const { slide } = defineProps<{ slide: Slide }>();

const { project, player, pickPhoto } = useStudio();
const layout = computed(() => LAYOUTS[slide.layout]!);
const fields = computed(() => layout.value.fields.filter((field) => !field.when || field.when(slide.data)));
const isFirst = computed(() => player.renderer.slides[0]?.id === slide.id);
// The transition this slide gets when it uses the one of the whole wrapped. It is read again when the project changes.
const current = computed(() => {
  void [project.value.theme.transition, project.value.seed, project.value.slides.length, player.state.count];
  return player.renderer.transitionName(player.renderer.slides.findIndex((s) => s.id === slide.id));
});
const options = (field: Field) => Object.entries(field.options!).map(([value, label]) => ({ value, label }));

async function addPhotos(event: Event, field: Field) {
  const target = event.target as HTMLInputElement;
  const files = [...(target.files ?? [])];
  target.value = "";
  for (const file of files) {
    if (slide.data[field.key].length >= field.max!) break;
    const id = await pickPhoto(file);
    if (id) slide.data[field.key].push(id);
  }
}

function setSeconds(event: Event) {
  const { value } = event.target as HTMLInputElement;
  slide.seconds = value ? Math.min(Math.max(Number(value), 2), 30) : null;
}

// The preview of a change only makes sense once the player knows about it.
const showTransition = () => setTimeout(() => player.showTransition(slide.id), 50);
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-start gap-3">
      <UIcon :name="layout.icon" class="mt-0.5 size-5 shrink-0 text-primary" />
      <div>
        <h2 class="font-semibold">{{ layout.label }}</h2>
        <p class="text-sm text-muted">{{ layout.help }}</p>
      </div>
    </div>

    <UFormField v-if="!isFirst" label="Transition into this slide">
      <div class="flex gap-2">
        <TransitionSelect v-model="slide.transition" own :current="current" class="min-w-0 flex-1" @update:model-value="showTransition" />
        <UButton icon="i-lucide-play" color="neutral" variant="soft" aria-label="Play the transition" title="Play the transition" @click="showTransition" />
      </div>
    </UFormField>
    <USeparator v-if="!isFirst" />

    <template v-for="field in fields" :key="field.key">
      <div v-if="field.type === 'toggle'">
        <USwitch v-model="slide.data[field.key]" :label="field.label" />
      </div>
      <BlocksField v-else-if="field.type === 'blocks'" :slide="slide" :max="field.max!" />
      <UFormField v-else :label="field.label" :help="field.hint">
        <UInput v-if="field.type === 'text'" v-model="slide.data[field.key]" :maxlength="field.max" :placeholder="field.placeholder" class="w-full" />
        <UTextarea v-else-if="field.type === 'textarea'" v-model="slide.data[field.key]" :maxlength="field.max" :rows="field.lines" autoresize class="w-full" />
        <USelect v-else-if="field.type === 'select'" v-model="slide.data[field.key]" :items="options(field)" class="w-full" />
        <USlider v-else-if="field.type === 'range'" v-model="slide.data[field.key]" :min="field.min" :max="field.max" :step="field.step" class="py-2" />
        <PhotoField v-else-if="field.type === 'image'" v-model="slide.data[field.key]" :label="field.label" />
        <div v-else-if="field.type === 'images'" class="flex flex-wrap gap-3">
          <PhotoField
            v-for="(photo, i) in slide.data[field.key]"
            :key="photo"
            :model-value="photo"
            :label="`Picture ${Number(i) + 1}`"
            @update:model-value="$event ? slide.data[field.key].splice(i, 1, $event) : slide.data[field.key].splice(i, 1)"
          />
          <label
            v-if="slide.data[field.key].length < field.max!"
            class="grid size-20 cursor-pointer place-items-center rounded-md border border-dashed border-accented bg-elevated text-center text-xs text-muted hover:border-primary hover:text-primary focus-within:outline-2 focus-within:outline-primary"
          >
            <span><UIcon name="i-lucide-image-plus" class="size-6" /><br>Add</span>
            <input type="file" accept="image/*" multiple class="sr-only" @change="addPhotos($event, field)">
          </label>
        </div>
        <RowsField v-else v-model="slide.data[field.key]" :field="field" :data="slide.data" />
      </UFormField>
    </template>

    <UFormField v-if="HEADER_PHOTO.includes(slide.layout) && slide.data.style !== 'quote'" label="Picture above the content">
      <PhotoField v-model="slide.photo" label="Picture above the content" />
    </UFormField>

    <USeparator />

    <UFormField label="Seconds">
      <UInput
        type="number"
        :min="2"
        :max="30"
        :placeholder="`${project.seconds}, same as the others`"
        :model-value="slide.seconds ?? undefined"
        class="w-full"
        @change="setSeconds"
      />
    </UFormField>
  </div>
</template>
