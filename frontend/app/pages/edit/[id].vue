<script setup lang="ts">
import { download, exportFile, LAYOUTS, projectAssets, videoName } from "~/engine";
import type { Project } from "~/engine";

const route = useRoute();
const toast = useToast();
const editor = useEditor();
const { project, entry, saveState, storing, problem, canUndo, canRedo } = editor;

const canvas = useTemplateRef("canvas");
const player = shallowRef<Player | null>(null);
const failed = ref("");
const exporting = ref(false);
const tab = ref("slide");
const selectedID = ref("");
const block = ref("");
const selected = computed(() => project.value?.slides.find((s) => s.id === selectedID.value));
const pickPhoto = usePhotoPicker();

useHead({ title: () => `${project.value?.title || "Untitled"} · Wrapped` });

// The parts of the editor only show up once there is a player, see the template.
const thumbs = new Thumbs((ref) => player.value?.assets.resolve(ref) ?? null);
provideStudio({
  project: project as Ref<Project>,
  get player() {
    return player.value!;
  },
  thumbs,
  selected,
  block,
  select,
  pickPhoto,
});

// wanted is a slide to show once the player knows about it, like one that was just added.
let wanted = "";

function select(id: string) {
  selectedID.value = id;
  block.value = "";
  wanted = player.value?.jumpTo(id) ? "" : id;
  if (isPhone.value && id) tab.value = "slide";
}

const isPhone = ref(false);
const phone = window.matchMedia("(max-width: 1023px)");
const checkPhone = () => {
  isPhone.value = phone.matches;
  if (!phone.matches && tab.value === "slides") tab.value = "slide";
};
checkPhone();
phone.addEventListener("change", checkPhone);

const tabs = computed(() => [
  ...(isPhone.value ? [{ value: "slides", label: "Slides", icon: "i-lucide-gallery-vertical" }] : []),
  { value: "slide", label: "Content", icon: "i-lucide-pencil" },
  { value: "design", label: "Design", icon: "i-lucide-palette" },
  { value: "music", label: "Music", icon: "i-lucide-music" },
]);

onMounted(async () => {
  const id = String(route.params.id);
  const token = route.hash.slice(1);
  if (token) {
    // The secret shouldn't stay in the address bar, where others see it and it ends up in screenshots.
    history.replaceState(history.state, "", `/edit/${id}`);
  }
  try {
    await editor.open(id, token);
  } catch (error) {
    failed.value = errorMessage(error);
    return;
  }
  const made = new Player(canvas.value!, true);
  made.assets.online = entry.value?.online?.id ?? "";
  made.show(toRaw(project.value!));
  player.value = made;
  thumbs.show(toRaw(project.value!));
  selectedID.value = project.value!.slides[0]?.id ?? "";
  if (isPhone.value) tab.value = "slides";
  await made.ready();
  if (selectedID.value) made.jumpTo(selectedID.value);
  thumbs.refresh();
  await saveThumb();
});

// The player draws a copy, so it never sees a change half done.
let queued = false;
watch(project, () => {
  if (queued) return;
  queued = true;
  requestAnimationFrame(() => {
    queued = false;
    if (!player.value || !project.value) return;
    const copy: Project = JSON.parse(JSON.stringify(project.value));
    player.value.show(copy);
    thumbs.show(copy);
    if (wanted && player.value.jumpTo(wanted)) wanted = "";
    clearTimeout(thumbTimer);
    thumbTimer = window.setTimeout(() => void saveThumb(), 3000);
    // Undo may have taken the open slide away.
    if (!selected.value) selectedID.value = copy.slides[0]?.id ?? "";
  });
}, { deep: true });

// Saving it online gives it another address.
watch(() => entry.value?.key, (key, old) => {
  if (!key || !old || key === old) return;
  history.replaceState({ ...history.state, current: `/edit/${key}` }, "", `/edit/${key}`);
  if (player.value) player.value.assets.online = key;
});

let thumbTimer = 0;

// saveThumb remembers a small picture for the list of wrappeds.
async function saveThumb() {
  if (!player.value?.state.count || player.value.state.playing || player.value.state.exporting) return;
  const thumb = (await player.value.picture(0, 180)).toDataURL("image/jpeg", 0.8);
  if (thumb !== entry.value?.thumb) await editor.patch({ thumb });
}

async function savePicture() {
  const { index } = player.value!.state;
  const picture = await player.value!.picture(index);
  picture.toBlob((blob) => blob && download(blob, `${videoName(project.value!.title)}-${index + 1}.png`));
}

async function saveFile() {
  // Files that were uploaded from another browser may not be here yet.
  await player.value!.assets.loadAll(projectAssets(project.value!));
  download(await exportFile(toRaw(project.value!)), `${videoName(project.value!.title)}.wrapped.json`);
}

async function solve(mine: boolean) {
  try {
    await editor.solve(mine);
  } catch (error) {
    toast.add({ title: "That didn't work", description: errorMessage(error), color: "error" });
  }
}

const SAVE = {
  local: { icon: "i-lucide-check", text: "Saved in this browser" },
  saved: { icon: "i-lucide-cloud-check", text: "Saved online" },
  saving: { icon: "i-lucide-loader-circle", text: "Saving…" },
  waiting: { icon: "i-lucide-cloud-upload", text: "Saving soon…" },
  failed: { icon: "i-lucide-cloud-off", text: "Not saved online" },
  conflict: { icon: "i-lucide-git-fork", text: "Changed somewhere else" },
} as const;

// shown is the state of the indicator: right after a change it is saving, until the change is stored in this browser.
const shown = computed(() => (storing.value && (saveState.value === "local" || saveState.value === "saved") ? "saving" : saveState.value));

// saveCopy makes a copy in this browser and opens it. Files that are only online are downloaded first, so it has them too.
async function saveCopy() {
  try {
    await player.value!.assets.loadAll(projectAssets(project.value!));
    const copy = JSON.parse(JSON.stringify(toRaw(project.value!)));
    copy.title = `${project.value!.title || "Untitled"} (copy)`.slice(0, 120);
    const key = await createEntry(copy);
    await navigateTo(`/edit/${key}`);
    toast.add({ title: "Copy saved", description: "You're editing the copy now. The original is on the start page.", icon: "i-lucide-copy-check" });
  } catch (error) {
    toast.add({ title: "The copy couldn't be saved", description: errorMessage(error), color: "error" });
  }
}

const isTyping = (target: EventTarget | null) => target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName));

function shortcut(event: KeyboardEvent) {
  if (!player.value || document.querySelector("[role=dialog]")) return;
  if ((event.ctrlKey || event.metaKey) && ["z", "y"].includes(event.key.toLowerCase())) {
    // Text fields undo letter by letter on their own, which would get mixed up with ours.
    event.preventDefault();
    if (event.key.toLowerCase() === "y" || event.shiftKey) editor.redo();
    else editor.undo();
    return;
  }
  if (isTyping(event.target) || event.ctrlKey || event.metaKey || event.altKey) return;
  const onButton = event.target instanceof HTMLElement && !!event.target.closest("button, a, [role]");
  if (event.key === " " && !onButton) {
    event.preventDefault();
    player.value.toggle();
  } else if (event.key === "ArrowLeft" && !onButton) {
    player.value.jump(player.value.state.index - 1);
  } else if (event.key === "ArrowRight" && !onButton) {
    player.value.jump(player.value.state.index + 1);
  }
}
window.addEventListener("keydown", shortcut);

onBeforeUnmount(() => {
  window.removeEventListener("keydown", shortcut);
  phone.removeEventListener("change", checkPhone);
  clearTimeout(thumbTimer);
  thumbs.close();
  player.value?.close();
});

// Blocks can only be moved while their slide stands still.
const isMovable = computed(() => {
  const state = player.value?.state;
  return !!state && selected.value?.layout === "free" && !selected.value.hidden && !state.playing && !state.exporting && player.value!.renderer.slides[state.index]?.id === selectedID.value;
});
</script>

<template>
  <div class="flex h-dvh flex-col">
    <header class="flex items-center gap-2 border-b border-default px-2 py-2 sm:px-3">
      <NuxtLink to="/" class="shrink-0 rounded-md focus-visible:outline-2 focus-visible:outline-primary" aria-label="All your wrappeds"><AppLogo class="size-8" /></NuxtLink>
      <template v-if="project && player">
        <UInput v-model="project.title" placeholder="Name your wrapped" aria-label="Name" :maxlength="120" variant="ghost" class="min-w-0 flex-1 sm:max-w-72" :ui="{ base: 'font-semibold' }" />
        <UPopover v-if="saveState !== 'conflict'" mode="click">
          <button type="button" class="flex shrink-0 items-center gap-1.5 rounded-md p-1 text-sm text-muted focus-visible:outline-2 focus-visible:outline-primary" :aria-label="SAVE[shown].text">
            <UIcon :name="SAVE[shown].icon" class="size-4" :class="[shown === 'saving' && 'motion-safe:animate-spin', shown === 'failed' && 'text-error', (shown === 'saved' || shown === 'local') && 'text-success']" />
            <span class="max-md:hidden" role="status">{{ SAVE[shown].text }}</span>
          </button>
          <template #content>
            <div class="w-64 space-y-2 p-3 text-sm">
              <p class="font-semibold">{{ SAVE[shown].text }}</p>
              <p v-if="problem" class="text-error">{{ problem }}</p>
              <p v-if="saveState === 'local'" class="text-muted">Use Share to save it online, or download it as a file.</p>
              <p v-else-if="saveState === 'failed'" class="text-muted">Your changes are safe in this browser.</p>
              <UButton v-if="saveState === 'failed'" label="Try again" size="xs" color="neutral" variant="soft" @click="editor.patch({ dirty: true }).then(editor.saveOnline).catch(() => {})" />
            </div>
          </template>
        </UPopover>
        <div class="ms-auto flex shrink-0 items-center gap-1">
          <ThemeToggle />
          <AiHelp v-if="entry" :entry="entry" :save-online="editor.saveOnline" />
          <UButton icon="i-lucide-undo-2" color="neutral" variant="ghost" aria-label="Undo" title="Undo" :disabled="!canUndo" @click="editor.undo()" />
          <UButton icon="i-lucide-redo-2" color="neutral" variant="ghost" aria-label="Redo" title="Redo" class="max-sm:hidden" :disabled="!canRedo" @click="editor.redo()" />
          <UDropdownMenu
            :items="[
              { label: 'Save as video', icon: 'i-lucide-clapperboard', onSelect: () => { exporting = true; } },
              { label: 'Save this slide as picture', icon: 'i-lucide-image-down', disabled: !player.state.count, onSelect: savePicture },
              { label: 'Save as copy', icon: 'i-lucide-copy-plus', onSelect: saveCopy },
              { label: 'Download as project file', icon: 'i-lucide-file-down', onSelect: saveFile },
            ]"
          >
            <UButton icon="i-lucide-download" color="neutral" variant="soft" aria-label="Save" title="Save" />
          </UDropdownMenu>
          <ShareDialog v-if="entry" :player="player" :entry="entry" :publish="editor.publish" :unpublish="editor.unpublish" :save-online="editor.saveOnline" />
        </div>
      </template>
    </header>

    <div v-if="saveState === 'conflict'" class="flex flex-wrap items-center gap-3 bg-warning/15 px-4 py-2 text-sm" role="alert">
      <p class="flex-1"><strong>This wrapped was changed somewhere else.</strong> Which version do you want to keep?</p>
      <UButton label="The other one" size="sm" color="neutral" variant="soft" @click="solve(false)" />
      <UButton label="This one" size="sm" color="warning" @click="solve(true)" />
    </div>

    <UEmpty v-if="failed" icon="i-lucide-search-x" title="This wrapped can't be opened" :description="failed" :actions="[{ label: 'Your wrappeds', to: '/' }]" class="m-auto" />

    <main v-show="!failed" class="grid min-h-0 flex-1 grid-rows-[minmax(0,46dvh)_minmax(0,1fr)] lg:grid-cols-[17rem_minmax(0,1fr)_24rem] lg:grid-rows-1">
      <aside v-if="player && !isPhone" class="min-h-0 border-e border-default" aria-label="Slides"><SlideList /></aside>
      <div v-else-if="!isPhone" />

      <section class="flex min-h-0 flex-col gap-2 p-2 lg:p-4" aria-label="Preview">
        <div class="grid min-h-0 flex-1 place-items-center [container-type:size]">
          <!-- As large as the space allows, always 9:16. -->
          <div class="relative h-[min(100cqh,177.78cqw)] w-[min(100cqw,56.25cqh)] overflow-hidden rounded-xl bg-elevated shadow-2xl">
            <canvas ref="canvas" width="1080" height="1920" class="size-full" role="img" aria-label="Preview of your wrapped" @click="player?.toggle()" />
            <FreeCanvas v-if="isMovable && selected" :slide="selected" />
          </div>
        </div>
        <TransportBar v-if="player" :player="player" />
      </section>

      <aside v-if="player && project" class="flex min-h-0 flex-col border-default max-lg:border-t lg:border-s" aria-label="Settings">
        <UTabs v-model="tab" :items="tabs" :content="false" variant="link" class="shrink-0" :ui="{ trigger: 'flex-1 justify-center', leadingIcon: 'max-sm:hidden' }" />
        <SlideList v-if="tab === 'slides'" class="min-h-0 flex-1" />
        <div v-else :key="tab + selectedID" class="scroll-list min-h-0 flex-1 p-4">
          <template v-if="tab === 'slide'">
            <UAlert v-if="selected?.hidden" icon="i-lucide-eye-off" color="neutral" variant="subtle" title="This slide is hidden" class="mb-4" :actions="[{ label: 'Show it', onClick: () => { selected!.hidden = false; } }]" />
            <SlideForm v-if="selected && LAYOUTS[selected.layout]" :slide="selected" />
            <UEmpty v-else icon="i-lucide-gallery-vertical" title="No slide is open" description="Add one or pick one from the list." />
          </template>
          <DesignPanel v-else-if="tab === 'design'" />
          <MusicPanel v-else />
        </div>
      </aside>
    </main>
    <ExportMenu v-if="player" v-model:open="exporting" :player="player" />
  </div>
</template>
