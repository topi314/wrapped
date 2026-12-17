<script setup lang="ts">
// A color picker with the hex code below it, to read, type or paste a color.
const model = defineModel<string>({ required: true });

const HEX = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i;
const typed = ref(model.value);
watch(model, (value) => (typed.value = value));
const valid = computed(() => HEX.test(typed.value.trim()));

function apply() {
  if (!valid.value) return;
  let hex = typed.value.trim().replace(/^#?/, "#").toLowerCase();
  // #abc is #aabbcc.
  if (hex.length === 4) hex = `#${[...hex.slice(1)].map((c) => c + c).join("")}`;
  model.value = hex;
  typed.value = hex;
}
</script>

<template>
  <div class="p-2">
    <UColorPicker :model-value="model" @update:model-value="model = $event!" />
    <UInput
      v-model="typed"
      aria-label="Hex code"
      maxlength="7"
      spellcheck="false"
      autocomplete="off"
      size="sm"
      class="mt-2 w-full font-mono"
      :color="valid ? 'neutral' : 'error'"
      :highlight="!valid"
      @input="valid && apply()"
      @keydown.enter="apply"
      @blur="valid ? apply() : (typed = model)"
    >
      <template #leading>
        <span class="size-4 rounded-sm border border-black/15 dark:border-white/25" :style="{ background: valid ? typed.trim().replace(/^#?/, '#') : model }" />
      </template>
    </UInput>
  </div>
</template>
