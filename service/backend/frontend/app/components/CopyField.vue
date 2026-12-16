<script setup lang="ts">
const { value, label, secret = false } = defineProps<{ value: string; label: string; secret?: boolean }>();

const copied = ref(false);
const shown = ref(false);

async function copy() {
  try {
    await navigator.clipboard.writeText(value);
    copied.value = true;
    setTimeout(() => (copied.value = false), 2000);
  } catch {
    // Then it can still be copied by hand.
    shown.value = true;
  }
}
</script>

<template>
  <UFormField :label="label">
    <div class="flex gap-2">
      <UInput :model-value="value" readonly :type="secret && !shown ? 'password' : 'text'" autocomplete="off" class="min-w-0 flex-1" @focus="($event.target as HTMLInputElement).select()" />
      <UButton v-if="secret" :icon="shown ? 'i-lucide-eye-off' : 'i-lucide-eye'" color="neutral" variant="soft" :aria-label="shown ? 'Hide' : 'Show'" @click="shown = !shown" />
      <UButton :label="copied ? 'Copied' : 'Copy'" :icon="copied ? 'i-lucide-check' : 'i-lucide-copy'" color="neutral" variant="soft" @click="copy" />
    </div>
  </UFormField>
</template>
