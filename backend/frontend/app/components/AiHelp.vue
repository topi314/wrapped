<script setup lang="ts">
import type { Entry } from "~/engine";

// Help from an AI with the wrapped in the editor: a message with its edit link, and how to connect an AI app.
const { entry, saveOnline } = defineProps<{ entry: Entry; saveOnline: () => Promise<void> }>();

const toast = useToast();
const open = ref(false);
const saving = ref(false);
const message = computed(() =>
  entry.online
    ? `Help me with my wrapped, using the Wrapped connector. Its edit link is ${editURL(entry.online.id, entry.online.token)} - first look at it with get_wrapped, then ask me what I'd like to change.`
    : "",
);

async function save() {
  saving.value = true;
  try {
    await saveOnline();
  } catch (error) {
    toast.add({ title: "It couldn't be saved online", description: errorMessage(error), color: "error" });
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <UModal v-model:open="open" title="Get help from your AI" description="Your AI can change this wrapped while you watch, and you can keep editing at the same time.">
    <UButton icon="i-lucide-sparkles" color="neutral" variant="ghost" aria-label="Get help from your AI" title="Get help from your AI" />
    <template #body>
      <div class="space-y-5 text-sm">
        <template v-if="entry.online">
          <div class="space-y-2">
            <CopyField label="Send this to your AI" :value="message" />
            <p class="text-muted">It has the secret edit link, so your AI can change this wrapped. Only send it to an AI you trust with it.</p>
          </div>
          <div class="space-y-2 border-t border-default pt-4">
            <p class="font-medium">Not connected yet? Pick your app for the steps:</p>
            <AiConnect :message="message" />
          </div>
        </template>
        <template v-else>
          <p class="text-muted">Right now this wrapped is only in this browser, where your AI can't reach it. Save it online first. Nothing is shared until you share it yourself.</p>
          <UButton label="Save online" icon="i-lucide-cloud-upload" :loading="saving" @click="save" />
        </template>
      </div>
    </template>
  </UModal>
</template>
