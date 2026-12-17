<script setup lang="ts">
import { importFile } from "~/engine";
import type { Entry } from "~/engine";

const toast = useToast();
const entries = ref<Entry[]>([]);
const removing = ref<Entry | null>(null);
const busy = ref(false);
const creating = ref(false);
const templates = useTemplateRef<HTMLElement>("templates");
const helpers = useTemplateRef<HTMLElement>("helpers");

// show goes to a section and lights up its buttons one after another, so a click does something even when they are on
// the screen already.
function show(section: HTMLElement) {
  const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  section.scrollIntoView({ behavior: calm ? "auto" : "smooth", block: "center" });
  const buttons = [...section.querySelectorAll("button")];
  buttons[0]!.focus({ preventScroll: true });
  const lit = { borderColor: "var(--ui-primary)", boxShadow: "0 0 0 3px color-mix(in srgb, var(--ui-primary) 45%, transparent)", backgroundColor: "var(--ui-bg-accented)" };
  buttons.forEach((button, i) => {
    button.getAnimations().forEach((animation) => animation.cancel());
    if (calm) button.animate([lit, lit], { duration: 1500 });
    else button.animate([{}, { ...lit, transform: "translateY(-6px)", offset: 0.3 }, { ...lit, offset: 0.65 }, {}], { duration: 1300, delay: 250 + i * 90, easing: "ease-out" });
  });
}

// renaming is the key of the wrapped whose name is being changed.
const renaming = ref<string | null>(null);
const newName = ref("");
function startRename(entry: Entry) {
  renaming.value = entry.key;
  newName.value = entry.project.title;
  nextTick(() => {
    // The id lands on the input itself.
    const field = document.getElementById(`name-${entry.key}`);
    (field instanceof HTMLInputElement ? field : field?.querySelector("input"))?.select();
  });
}
async function rename(entry: Entry) {
  if (renaming.value !== entry.key) return;
  renaming.value = null;
  if (newName.value.trim() === entry.project.title) return;
  try {
    await renameEntry(entry, newName.value);
  } catch (error) {
    toast.add({ title: "It couldn't be renamed", description: errorMessage(error), color: "error" });
  }
  await reload();
}

// sharing is the key of the wrapped whose share dialog is open.
const sharing = ref<string | null>(null);
async function stopSharing() {
  sharing.value = null;
  await reload();
}

const reload = async () => {
  entries.value = await loadEntries().catch(() => []);
};
onMounted(reload);

async function create(template: Template) {
  if (creating.value) return;
  creating.value = true;
  try {
    const taken = entries.value.map((entry) => entry.project.title);
    await navigateTo(`/edit/${await createEntry(fromTemplate(template, taken))}`);
  } catch (error) {
    toast.add({ title: "This browser doesn't let the page store anything", description: errorMessage(error), color: "error" });
  } finally {
    creating.value = false;
  }
}

async function open(event: Event) {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  target.value = "";
  if (!file) return;
  try {
    await navigateTo(`/edit/${await createEntry(await importFile(file))}`);
  } catch (error) {
    toast.add({ title: "This file can't be opened", description: errorMessage(error), color: "error" });
  }
}

async function remove() {
  busy.value = true;
  try {
    await removeEntry(removing.value!);
    removing.value = null;
    await reload();
  } catch (error) {
    toast.add({ title: "It couldn't be deleted", description: errorMessage(error), color: "error" });
  } finally {
    busy.value = false;
  }
}

// The version that runs, from the backend: the branch or tag it was built from, and its commit.
const build = ref<{ label: string; link: string } | null>(null);
onMounted(async () => {
  const health = await api.health().catch(() => null);
  if (!health) return;
  const commit = /^[0-9a-f]{7,}$/.test(health.commit) ? health.commit : "";
  build.value = {
    label: [health.version, commit.slice(0, 7)].filter(Boolean).join(" · "),
    link: commit ? `https://github.com/topi314/wrapped/commit/${commit}` : "https://github.com/topi314/wrapped",
  };
});

const day = (time: number) => new Date(time).toLocaleDateString(undefined, { dateStyle: "medium" });
</script>

<template>
  <div class="overflow-x-clip">
    <header class="mx-auto flex max-w-6xl items-center gap-2 px-4 py-4">
      <AppLogo class="size-9" />
      <span class="font-display font-bold">Wrapped</span>
      <label class="ms-auto flex cursor-pointer items-center gap-2 rounded-md px-3 py-1.5 text-sm font-semibold hover:bg-elevated focus-within:outline-2 focus-within:outline-primary">
        <UIcon name="i-lucide-folder-open" class="size-4" /> Open a project file
        <input type="file" accept=".json,application/json" class="sr-only" @change="open">
      </label>
      <ThemeToggle />
    </header>

    <main class="mx-auto max-w-6xl px-4 pb-20">
      <section class="grid items-center gap-10 py-8 lg:grid-cols-[1fr_1.1fr] lg:py-14">
        <div>
          <h1 class="font-display text-4xl leading-[1.12] font-extrabold text-balance sm:text-5xl">Wrap up anything.</h1>
          <p class="mt-5 max-w-md text-lg text-muted">Your year, your group chat, your club. Fill in the slides, pick a design and a song, then send a link people swipe through or save it as a video.</p>
          <div class="mt-7 flex flex-wrap gap-3">
            <UButton label="Start with a template" icon="i-lucide-arrow-down" size="xl" @click="show(templates!)" />
            <UButton label="Get help from your AI" icon="i-lucide-sparkles" size="xl" color="neutral" variant="soft" @click="show(helpers!)" />
          </div>
        </div>
        <HomeShowcase />
      </section>

      <section v-if="entries.length" class="py-8" aria-labelledby="yours">
        <h2 id="yours" class="font-display text-xl font-bold">Your wrappeds</h2>
        <p class="mt-1 text-sm text-muted">This browser remembers them. Keep the edit link of those you want to open elsewhere.</p>
        <ul class="mt-5 grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
          <li v-for="entry in entries" :key="entry.key" class="group relative">
            <NuxtLink :to="`/edit/${entry.key}`" class="block rounded-xl focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary">
              <img v-if="entry.thumb" :src="entry.thumb" alt="" class="aspect-9/16 w-full rounded-xl object-cover ring-1 ring-black/10 dark:ring-white/10 group-hover:ring-2 group-hover:ring-primary">
              <span v-else class="grid aspect-9/16 w-full place-items-center rounded-xl bg-elevated"><AppLogo class="size-12 opacity-50" /></span>
            </NuxtLink>
            <UInput
              v-if="renaming === entry.key"
              :id="`name-${entry.key}`"
              v-model="newName"
              aria-label="Name"
              placeholder="Untitled"
              :maxlength="120"
              size="sm"
              class="mt-1.5 w-full"
              autofocus
              @keydown.enter="rename(entry)"
              @keydown.esc="renaming = null"
              @blur="rename(entry)"
            />
            <div v-else class="mt-2 flex items-center gap-1">
              <NuxtLink :to="`/edit/${entry.key}`" class="min-w-0 truncate font-semibold hover:underline">{{ entry.project.title || "Untitled" }}</NuxtLink>
              <UButton icon="i-lucide-pencil" color="neutral" variant="ghost" size="xs" class="shrink-0" :aria-label="`Rename ${entry.project.title || 'Untitled'}`" title="Rename" @click="startRename(entry)" />
            </div>
            <span class="flex items-center gap-1 text-xs text-muted">
              <UIcon :name="entry.online?.publishedAt ? 'i-lucide-globe' : entry.online ? 'i-lucide-cloud' : 'i-lucide-hard-drive'" class="size-3.5" />
              {{ entry.online?.publishedAt ? "Shared" : entry.online ? "Online" : "Only here" }} · {{ day(entry.changedAt) }}
            </span>
            <div class="absolute end-2 top-2 flex gap-1">
              <UButton icon="i-lucide-send" color="neutral" variant="solid" size="sm" :aria-label="`Share ${entry.project.title || 'Untitled'}`" :title="entry.online?.publishedAt ? 'Share the link' : 'Share'" @click="sharing = entry.key" />
              <UButton icon="i-lucide-trash-2" color="neutral" variant="solid" size="sm" :aria-label="`Delete ${entry.project.title || 'Untitled'}`" title="Delete" @click="removing = entry" />
            </div>
          </li>
        </ul>
      </section>

      <section ref="templates" class="py-8" aria-labelledby="start">
        <h2 id="start" class="font-display text-xl font-bold">Start a new one</h2>
        <ul class="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <li v-for="template in TEMPLATES" :key="template.key">
            <button type="button" class="flex size-full items-center gap-4 rounded-xl border border-default bg-muted p-3 text-start hover:border-primary hover:bg-elevated focus-visible:outline-2 focus-visible:outline-primary" @click="create(template)">
              <TemplatePreview :template="template" class="w-16 shrink-0" />
              <span>
                <span class="block font-semibold">{{ template.label }}</span>
                <span class="mt-1 block text-sm text-muted">{{ template.text }}</span>
              </span>
            </button>
          </li>
        </ul>
      </section>

      <section class="py-8" aria-labelledby="ai">
        <h2 id="ai" class="font-display text-xl font-bold">Get help from your AI</h2>
        <p class="mt-1 max-w-2xl text-sm text-muted">
          Connect Claude, ChatGPT, Gemini or another AI app once, then ask it for help, like "turn these notes into a wrapped".
          It gives you an edit link, where you watch the slides appear and finish it your way. Pick your app for the steps:
        </p>
        <div ref="helpers" class="mt-5"><AiConnect /></div>
      </section>
    </main>

    <footer class="flex flex-wrap items-center justify-center gap-x-3 gap-y-2 border-t border-default px-5 pt-5 pb-6 text-center text-sm text-muted">
      <p>Made with ❤️ by <a href="https://github.com/topi314" class="text-highlighted underline hover:no-underline">topi314</a> &bullet; Source code available on <a href="https://github.com/topi314/wrapped" class="text-highlighted underline hover:no-underline">GitHub</a></p>
      <a href="https://ko-fi.com/topi3141" target="_blank" rel="noreferrer" class="inline-flex items-center gap-1.5 rounded-lg border border-default bg-elevated px-3 py-1 text-highlighted hover:bg-accented">
        <UIcon name="i-lucide-coffee" class="size-4" /> Support me on Ko-fi
      </a>
      <p class="flex basis-full flex-wrap justify-center gap-x-3 text-xs">
        <NuxtLink to="/privacy" class="hover:text-highlighted hover:underline">Privacy and takedowns</NuxtLink>
        <a v-if="build" :href="build.link" class="font-mono text-dimmed hover:text-highlighted hover:underline" title="The version that runs">{{ build.label }}</a>
      </p>
    </footer>

    <ListShare v-if="sharing" :key="sharing" :entry-key="sharing" @done="stopSharing" />

    <UModal
      :open="!!removing"
      :title="`Delete ${removing?.project.title || 'this wrapped'}?`"
      :description="removing?.online ? 'It is deleted online too, so its links stop working for everybody. This can\'t be undone.' : 'It is only in this browser, so it is gone for good.'"
      @update:open="removing = null"
    >
      <template #footer>
        <UButton label="Keep it" color="neutral" variant="soft" @click="removing = null" />
        <UButton label="Delete" color="error" :loading="busy" @click="remove" />
      </template>
    </UModal>
  </div>
</template>
