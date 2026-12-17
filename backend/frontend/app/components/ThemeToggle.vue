<script setup lang="ts">
// Switches between following the device, light and dark, one after the other.
const colorMode = useColorMode();

const MODES = [
  { value: "system", label: "Like the device", icon: "i-lucide-sun-moon" },
  { value: "light", label: "Light", icon: "i-lucide-sun" },
  { value: "dark", label: "Dark", icon: "i-lucide-moon" },
];
const current = computed(() => MODES.find((m) => m.value === colorMode.preference) ?? MODES[0]!);
const next = computed(() => MODES[(MODES.indexOf(current.value) + 1) % MODES.length]!);
</script>

<template>
  <ClientOnly>
    <UButton
      :icon="current.icon"
      color="neutral"
      variant="ghost"
      :aria-label="`Colors: ${current.label}. Switch to ${next.label.toLowerCase()}`"
      :title="`Colors: ${current.label}`"
      @click="colorMode.preference = next.value"
    />
    <template #fallback>
      <span class="size-8" />
    </template>
  </ClientOnly>
</template>
