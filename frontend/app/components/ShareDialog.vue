<script setup lang="ts">
import type { Entry } from "~/engine";

const { player, entry, publish, unpublish, saveOnline, startOpen = false, trigger = true } = defineProps<{
  player: Player;
  entry: Entry;
  publish: (poster: string) => Promise<void>;
  unpublish: () => Promise<void>;
  saveOnline: () => Promise<void>;
  // startOpen opens it right away. Without trigger it has no button of its own, and closed tells when it closes.
  startOpen?: boolean;
  trigger?: boolean;
}>();
const emit = defineEmits<{ closed: [] }>();

const toast = useToast();
const open = ref(startOpen);
watch(open, (isOpen) => !isOpen && emit("closed"));
const busy = ref("");
const link = computed(() => (entry.online ? shareURL(entry.online.id) : ""));
const isPublic = computed(() => !!entry.online?.publishedAt);

async function run(name: string, action: () => Promise<void>, done: string) {
  busy.value = name;
  try {
    await action();
    toast.add({ title: done, color: "success" });
  } catch (error) {
    toast.add({ title: "That didn't work", description: errorMessage(error), color: "error" });
  } finally {
    busy.value = "";
  }
}

// poster makes the picture for link previews: the first slide in front, the next two fanned out behind it like cards,
// all on a blurred copy of the first.
async function poster(): Promise<string> {
  const count = Math.min(player.state.count, 3);
  // One after the other, since they share the canvas of the player.
  const slides: HTMLCanvasElement[] = [];
  for (let i = 0; i < count; i++) slides.push(await player.picture(i, 540));
  const cover = slides[0]!;
  const canvas = document.createElement("canvas");
  canvas.width = 1200;
  canvas.height = 630;
  const ctx = canvas.getContext("2d")!;
  // Drawn tiny and large again, which every browser can do, unlike blur filters.
  const small = document.createElement("canvas");
  small.width = 12;
  small.height = 21;
  small.getContext("2d")!.drawImage(cover, 0, 0, 12, 21);
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(small, 0, 4, 12, 12, -60, -60, 1320, 750);
  ctx.fillStyle = "rgba(10, 8, 18, 0.4)";
  ctx.fillRect(0, 0, 1200, 630);

  const card = (slide: HTMLCanvasElement, x: number, height: number, angle: number) => {
    const width = (height * slide.width) / slide.height;
    const radius = height * 0.035;
    ctx.save();
    ctx.translate(x, 330);
    ctx.rotate((angle * Math.PI) / 180);
    ctx.shadowColor = "rgba(0, 0, 0, 0.5)";
    ctx.shadowBlur = 40;
    ctx.shadowOffsetY = 8;
    ctx.beginPath();
    ctx.roundRect(-width / 2, -height / 2, width, height, radius);
    ctx.fillStyle = "#000";
    ctx.fill();
    ctx.shadowColor = "transparent";
    ctx.clip();
    ctx.drawImage(slide, -width / 2, -height / 2, width, height);
    ctx.restore();
  };
  if (slides[2]) card(slides[2], 600 + 250, 480, 10);
  if (slides[1]) card(slides[1], slides[2] ? 600 - 250 : 600 + 230, 480, slides[2] ? -10 : 9);
  card(cover, 600, 570, 0);
  return canvas.toDataURL("image/jpeg", 0.85).split(",")[1]!;
}

const share = () => navigator.share({ url: link.value, title: player.project?.title || "Wrapped" }).catch(() => {});
const canShare = "share" in navigator;
</script>

<template>
  <UModal
    v-model:open="open"
    title="Share your wrapped"
    description="Everybody with the link can watch it and save it as a video."
  >
    <UButton v-if="trigger" :label="entry.unpublished && isPublic ? 'Update' : 'Share'" icon="i-lucide-send" />
    <template #body>
      <!-- One click saves it online and publishes it, then both links are there. -->
      <div v-if="!entry.online" class="space-y-3">
        <p class="text-sm text-muted">
          Right now your wrapped is only in this browser. Save it online to get a link to share, and a secret link to keep working on it anywhere. Only people
          you send the link to can watch it.
        </p>
        <UButton
          label="Save online"
          icon="i-lucide-cloud-upload"
          size="lg"
          block
          :loading="busy === 'save'"
          :disabled="!player.state.count"
          @click="run('save', async () => { await saveOnline(); await publish(await poster()); }, 'Your wrapped is online')"
        />
      </div>
      <div v-else class="space-y-6">
        <section class="space-y-3">
          <h3 class="font-semibold">Share it</h3>
          <template v-if="isPublic">
            <CopyField label="Link to watch" :value="link" />
            <UAlert v-if="entry.unpublished" color="warning" variant="subtle" title="You changed something since then" description="Others still see the version from before." />
            <div class="flex flex-wrap gap-2">
              <UButton v-if="entry.unpublished" label="Publish the changes" icon="i-lucide-refresh-cw" :loading="busy === 'publish'" @click="run('publish', async () => publish(await poster()), 'Everybody sees the new version now')" />
              <UButton v-if="canShare" label="Send" icon="i-lucide-share-2" color="neutral" variant="soft" @click="share" />
              <UButton label="Watch" icon="i-lucide-play" color="neutral" variant="soft" :to="link" target="_blank" />
              <UButton label="Take offline" icon="i-lucide-eye-off" color="error" variant="ghost" :loading="busy === 'unpublish'" @click="run('unpublish', unpublish, 'The link doesn\'t work anymore')" />
            </div>
          </template>
          <template v-else>
            <p class="text-sm text-muted">Get a link everybody can watch. You can take it offline again anytime.</p>
            <UButton label="Get a link to share" icon="i-lucide-link" size="lg" block :loading="busy === 'publish'" :disabled="!player.state.count" @click="run('publish', async () => publish(await poster()), 'Your wrapped is online')" />
          </template>
        </section>

        <USeparator />

        <section class="space-y-3">
          <h3 class="font-semibold">Keep working on it later</h3>
          <CopyField label="Secret edit link" :value="editURL(entry.online.id, entry.online.token)" secret />
          <p class="text-sm text-muted">
            Save this link somewhere. Whoever has it can change or delete your wrapped, and there are no accounts, so nobody can give it back to you when it's lost.
            This browser remembers it too.
          </p>
        </section>
      </div>
    </template>
  </UModal>
</template>
