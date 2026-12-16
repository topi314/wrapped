<script setup lang="ts">
import { importFile } from "~/engine";
import type { Entry } from "~/engine";

const toast = useToast();
const entries = ref<Entry[]>([]);
const removing = ref<Entry | null>(null);
const busy = ref(false);

const reload = async () => {
  entries.value = await loadEntries().catch(() => []);
};
onMounted(reload);

async function create(template: Template) {
  try {
    await navigateTo(`/edit/${await createEntry(fromTemplate(template))}`);
  } catch (error) {
    toast.add({ title: "This browser doesn't let the page store anything", description: errorMessage(error), color: "error" });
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
    </header>

    <main class="mx-auto max-w-6xl px-4 pb-20">
      <section class="grid items-center gap-10 py-8 lg:grid-cols-[1fr_1.1fr] lg:py-14">
        <div>
          <h1 class="font-display text-4xl leading-[1.12] font-extrabold text-balance sm:text-5xl">Wrap up anything.</h1>
          <p class="mt-5 max-w-md text-lg text-muted">Your year, your group chat, your club. Fill in the slides, pick a design and a song, then send a link people swipe through or save it as a video.</p>
          <UButton label="Start with a template" icon="i-lucide-arrow-down" size="xl" class="mt-7" to="#templates" />
        </div>
        <HomeShowcase />
      </section>

      <section v-if="entries.length" class="py-8" aria-labelledby="yours">
        <h2 id="yours" class="font-display text-xl font-bold">Your wrappeds</h2>
        <p class="mt-1 text-sm text-muted">This browser remembers them. Keep the edit link of those you want to open elsewhere.</p>
        <ul class="mt-5 grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
          <li v-for="entry in entries" :key="entry.key" class="group relative">
            <NuxtLink :to="`/edit/${entry.key}`" class="block rounded-xl focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary">
              <img v-if="entry.thumb" :src="entry.thumb" alt="" class="aspect-9/16 w-full rounded-xl object-cover ring-1 ring-white/10 group-hover:ring-2 group-hover:ring-primary">
              <span v-else class="grid aspect-9/16 w-full place-items-center rounded-xl bg-elevated"><AppLogo class="size-12 opacity-50" /></span>
              <span class="mt-2 block truncate font-semibold">{{ entry.project.title || "Untitled" }}</span>
              <span class="flex items-center gap-1 text-xs text-muted">
                <UIcon :name="entry.online?.publishedAt ? 'i-lucide-globe' : entry.online ? 'i-lucide-cloud' : 'i-lucide-hard-drive'" class="size-3.5" />
                {{ entry.online?.publishedAt ? "Shared" : entry.online ? "Online" : "Only here" }} · {{ day(entry.changedAt) }}
              </span>
            </NuxtLink>
            <UButton icon="i-lucide-trash-2" color="neutral" variant="solid" size="sm" class="absolute end-2 top-2" :aria-label="`Delete ${entry.project.title || 'Untitled'}`" @click="removing = entry" />
          </li>
        </ul>
      </section>

      <section id="templates" class="scroll-mt-6 py-8" aria-labelledby="start">
        <h2 id="start" class="font-display text-xl font-bold">Start a new one</h2>
        <ul class="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <li v-for="template in TEMPLATES" :key="template.key">
            <button type="button" class="flex size-full flex-col rounded-xl border border-default bg-muted p-5 text-start hover:border-primary hover:bg-elevated focus-visible:outline-2 focus-visible:outline-primary" @click="create(template)">
              <span class="font-semibold">{{ template.label }}</span>
              <span class="mt-1 text-sm text-muted">{{ template.text }}</span>
            </button>
          </li>
        </ul>
      </section>
    </main>

    <footer class="mx-auto flex max-w-6xl flex-wrap gap-x-5 gap-y-2 border-t border-default px-4 py-6 text-sm text-muted">
      <span>Made by <a href="https://topi.wtf" class="underline hover:text-highlighted">topi</a></span>
      <NuxtLink to="/privacy" class="underline hover:text-highlighted">Privacy and takedowns</NuxtLink>
      <a href="https://github.com/topi314/wrapped" class="underline hover:text-highlighted">Source code</a>
    </footer>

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
