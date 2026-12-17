<script setup lang="ts">
// The share dialog for a wrapped on the start page. The wrapped is loaded like in the editor, on a canvas nobody sees,
// because publishing needs a picture of it for link previews.
const { entryKey } = defineProps<{ entryKey: string }>();
const emit = defineEmits<{ done: [] }>();

const toast = useToast();
const canvas = useTemplateRef<HTMLCanvasElement>("canvas");
const editor = useEditor();
const player = shallowRef<Player | null>(null);

onMounted(async () => {
  try {
    await editor.open(entryKey, "");
    const made = new Player(canvas.value!, true);
    made.show(toRaw(editor.project.value!));
    await made.ready();
    player.value = made;
  } catch (error) {
    toast.add({ title: "This wrapped couldn't be opened", description: errorMessage(error), color: "error" });
    emit("done");
  }
});

onBeforeUnmount(() => player.value?.close());
</script>

<template>
  <canvas ref="canvas" width="1080" height="1920" class="hidden" aria-hidden="true" />
  <ShareDialog
    v-if="player && editor.entry.value"
    :player="player"
    :entry="editor.entry.value"
    :publish="editor.publish"
    :unpublish="editor.unpublish"
    :save-online="editor.saveOnline"
    :trigger="false"
    start-open
    @closed="emit('done')"
  />
</template>
