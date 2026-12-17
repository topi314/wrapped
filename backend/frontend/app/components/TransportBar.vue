<script setup lang="ts">
const { player } = defineProps<{ player: Player }>();

const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;
const atStart = computed(() => player.state.index <= 0);
const atEnd = computed(() => player.state.index >= player.state.count - 1);
</script>

<template>
  <div class="flex items-center justify-center gap-1">
    <span class="w-20 text-xs text-muted tabular-nums">{{ clock(player.state.time) }} / {{ clock(player.state.duration) }}</span>
    <UButton icon="i-lucide-skip-back" color="neutral" variant="ghost" aria-label="First slide" title="First slide" :disabled="atStart" @click="player.jump(0)" />
    <UButton icon="i-lucide-chevron-left" color="neutral" variant="ghost" aria-label="Previous slide" title="Previous slide" :disabled="atStart" @click="player.jump(player.state.index - 1)" />
    <UButton
      :icon="player.state.playing ? 'i-lucide-pause' : 'i-lucide-play'"
      size="lg"
      color="neutral"
      variant="solid"
      class="rounded-full"
      :aria-label="player.state.playing ? 'Pause' : 'Play'"
      :title="player.state.playing ? 'Pause (Space)' : 'Play (Space)'"
      :disabled="!player.state.count || player.state.exporting"
      @click="player.toggle()"
    />
    <UButton icon="i-lucide-chevron-right" color="neutral" variant="ghost" aria-label="Next slide" title="Next slide" :disabled="atEnd" @click="player.jump(player.state.index + 1)" />
    <UButton icon="i-lucide-skip-forward" color="neutral" variant="ghost" aria-label="Last slide" title="Last slide" :disabled="atEnd" @click="player.jump(player.state.count - 1)" />
    <UPopover>
      <UButton :icon="player.state.volume ? 'i-lucide-volume-2' : 'i-lucide-volume-x'" color="neutral" variant="ghost" aria-label="Volume" title="Volume" />
      <template #content>
        <div class="w-44 p-3">
          <USlider :model-value="player.state.volume * 100" aria-label="Volume" @update:model-value="player.setVolume(Number($event) / 100)" />
          <p class="mt-2 text-xs text-muted">Only for listening. Videos keep the full volume.</p>
        </div>
      </template>
    </UPopover>
    <slot />
  </div>
</template>
