<script setup lang="ts">
import { addSong, TRACKS } from "~/engine";

const { project, player } = useStudio();
const toast = useToast();
const music = computed(() => project.value.music);
const input = useTemplateRef("input");
const loading = ref(false);
const failed = ref(false);
const length = ref(0);

const CUSTOM = "custom";
const NONE = "none";
const choice = computed(() => (music.value.source === "track" ? music.value.track : music.value.source));
const tracks = Object.entries(TRACKS).map(([value, label]) => ({ value, label }));

function choose(value: string) {
  if (value === CUSTOM) {
    if (music.value.asset) Object.assign(music.value, { source: CUSTOM, start: 0 });
    else input.value?.click();
  } else if (value === NONE) {
    Object.assign(music.value, { source: NONE, start: 0 });
  } else {
    Object.assign(music.value, { source: "track", track: value, start: 0 });
  }
}

async function upload(event: Event) {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  target.value = "";
  if (!file) return;
  const limits = await api.limits().catch(() => null);
  if (limits && file.size > limits.audio_size) {
    toast.add({ title: "This song is too large to share", description: `It may have up to ${Math.floor(limits.audio_size / 1024 / 1024)} MB. An MP3 is usually much smaller.`, color: "error" });
    return;
  }
  loading.value = true;
  try {
    // Decoding it tells whether the browser can play it at all.
    await new OfflineAudioContext(2, 1, 48000).decodeAudioData(await file.arrayBuffer());
    const asset = await addSong(file);
    Object.assign(music.value, { source: CUSTOM, asset, name: file.name.replace(/\.[^.]+$/, "").slice(0, 120), start: 0 });
  } catch {
    toast.add({ title: "This browser can't play that file", description: "Try an MP3.", color: "error" });
  } finally {
    loading.value = false;
  }
}

watch(() => [music.value.source, music.value.track, music.value.asset], async () => {
  loading.value = true;
  // The player gets the change in the next moment.
  await new Promise((resolve) => setTimeout(resolve, 60));
  failed.value = !(await player.loadMusic());
  length.value = player.music.buffer?.duration ?? 0;
  loading.value = false;
  if (player.state.playing) {
    player.pause();
    player.play();
  }
}, { immediate: true });

const latest = computed(() => Math.max(Math.floor(length.value - 5), 0));
const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;

// Letting go of the slider plays the song from there.
function listen() {
  setTimeout(() => player.restart(), 60);
}
</script>

<template>
  <div class="space-y-4">
    <fieldset class="space-y-2">
      <legend class="mb-2 text-sm font-medium">Song</legend>
      <button
        v-for="track in [...tracks, { value: NONE, label: 'No music' }]"
        :key="track.value"
        type="button"
        class="flex w-full items-center gap-3 rounded-lg border p-3 text-start text-sm font-semibold hover:bg-elevated focus-visible:outline-2 focus-visible:outline-primary"
        :class="choice === track.value ? 'border-primary bg-elevated' : 'border-default'"
        :aria-pressed="choice === track.value"
        @click="choose(track.value)"
      >
        <UIcon :name="track.value === NONE ? 'i-lucide-volume-off' : 'i-lucide-music'" class="size-4 text-muted" /> {{ track.label }}
      </button>
      <div class="flex items-center gap-2 rounded-lg border p-1.5" :class="choice === CUSTOM ? 'border-primary bg-elevated' : 'border-default'">
        <button type="button" class="flex min-w-0 flex-1 items-center gap-3 rounded-md p-1.5 text-start text-sm font-semibold focus-visible:outline-2 focus-visible:outline-primary" :aria-pressed="choice === CUSTOM" @click="choose(CUSTOM)">
          <UIcon name="i-lucide-upload" class="size-4 shrink-0 text-muted" />
          <span class="truncate">{{ music.asset ? music.name || "Your song" : "Upload your own song" }}</span>
        </button>
        <UButton v-if="music.asset" label="Replace" size="xs" color="neutral" variant="soft" @click="input?.click()" />
      </div>
      <input ref="input" type="file" accept="audio/*,.mp3,.m4a,.ogg,.flac,.wav" class="hidden" tabindex="-1" @change="upload">
    </fieldset>

    <p v-if="loading" class="text-sm text-muted" role="status">Loading the song…</p>
    <UAlert v-else-if="failed" color="warning" variant="subtle" title="The song couldn't be loaded" description="Upload it again, or pick another one." />
    <UFormField v-else-if="latest > 0 && music.source !== NONE" label="Starts at" :hint="`${clock(music.start)} of ${clock(length)}`" help="Skip the quiet beginning of a song.">
      <USlider v-model="music.start" :min="0" :max="latest" class="py-2" @change="listen" />
    </UFormField>

    <p class="text-sm text-muted">Only upload music you're allowed to share. Everybody with the link to your wrapped can hear it.</p>
  </div>
</template>
