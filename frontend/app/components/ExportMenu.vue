<script setup lang="ts">
import { usableFormats } from "~/engine";

// Creates the video of what the player shows.
const { player } = defineProps<{ player: Player }>();
const open = defineModel<boolean>("open", { default: false });

const FORMAT = "wrapped-format";
const formats = ref<{ value: string; label: string }[]>([]);
const format = ref("mp4");

onMounted(async () => {
  formats.value = await usableFormats(player.canvas);
  const last = localStorage.getItem(FORMAT);
  format.value = (formats.value.find((f) => f.value === last) ?? formats.value[0])?.value ?? "gif";
});

watch(open, (isOpen) => {
  if (isOpen) player.state.status = player.state.exporting ? player.state.status : "";
});

function start() {
  localStorage.setItem(FORMAT, format.value);
  void player.save(format.value);
}
</script>

<template>
  <UModal v-model:open="open" title="Save as video" description="The video is made in your browser, nothing is uploaded." :dismissible="!player.state.exporting">
    <slot />
    <template #body>
      <div class="space-y-4">
        <UFormField label="Format">
          <USelect v-model="format" :items="formats" :disabled="player.state.exporting" class="w-full" />
        </UFormField>
        <UProgress v-if="player.state.exporting" :model-value="player.state.progress * 100" />
        <p v-if="player.state.status" class="text-sm text-muted" role="status">{{ player.state.status }}</p>
      </div>
    </template>
    <template #footer>
      <UButton v-if="player.state.exporting" label="Cancel" color="neutral" variant="soft" @click="player.cancel()" />
      <UButton v-else label="Create video" icon="i-lucide-clapperboard" :disabled="!player.state.count" @click="start" />
    </template>
  </UModal>
</template>
