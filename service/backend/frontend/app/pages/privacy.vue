<script setup lang="ts">
useHead({ title: "Privacy · Wrapped" });
const { data: limits } = useAsyncData("limits", () => api.limits().catch(() => null));
</script>

<template>
  <main class="mx-auto max-w-2xl space-y-8 px-4 py-10">
    <NuxtLink to="/" class="inline-flex items-center gap-2 font-semibold hover:text-primary"><UIcon name="i-lucide-arrow-left" /> Wrapped</NuxtLink>
    <h1 class="font-display text-3xl font-bold">Privacy and takedowns</h1>
    <section class="space-y-2">
      <h2 class="text-lg font-semibold">In your browser</h2>
      <p class="text-muted">Your wrappeds, pictures and songs are stored in your browser while you work on them. Videos are made there too. There are no accounts, no ads and no tracking.</p>
    </section>
    <section class="space-y-2">
      <h2 class="text-lg font-semibold">On the server</h2>
      <p class="text-muted">
        Only when you save a wrapped online or share it, its texts, pictures and song are uploaded. After you publish it, everybody with the link can see them.
        Before that, only those with the secret edit link can open it.
      </p>
      <p v-if="limits?.draft_days" class="text-muted">A wrapped that was never published is deleted {{ limits.draft_days }} days after its last change.</p>
      <p class="text-muted">To limit abuse, the server counts for a few hours how much an IP address saves and uploads.</p>
    </section>
    <section class="space-y-2">
      <h2 class="text-lg font-semibold">Delete or report one</h2>
      <p class="text-muted">
        You can delete your own wrappeds on the start page, which also removes them from the server. If somebody shared something that shouldn't be online, like a picture of you or your music,
        write to <a href="mailto:hi@topi.wtf" class="underline hover:text-highlighted">hi@topi.wtf</a> with the link.
      </p>
    </section>
  </main>
</template>
