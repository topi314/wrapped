<script setup lang="ts">
import type { Field, SlideData } from "~/engine";

type Row = Record<string, string | null>;

const rows = defineModel<Row[]>({ required: true });
const { field, data } = defineProps<{ field: Field; data: SlideData }>();

const columns = computed(() => field.columns!.filter((c) => !c.when || c.when(data)));
const texts = computed(() => columns.value.filter((c) => c.type !== "image"));
const max = computed(() => field.max ?? 50);
const list = useTemplateRef("list");

const empty = (): Row => Object.fromEntries(field.columns!.map((c) => [c.key, c.type === "image" ? null : ""]));

function focus(row: number, column = 0) {
  void nextTick(() => list.value?.querySelectorAll("li")[row]?.querySelectorAll<HTMLInputElement>("input:not([type=file])")[column]?.focus());
}

function add(after = rows.value.length - 1) {
  if (rows.value.length >= max.value) return;
  rows.value.splice(after + 1, 0, empty());
  focus(after + 1);
}

function remove(i: number) {
  rows.value.splice(i, 1);
  if (rows.value.length) focus(Math.max(i - 1, 0));
}

function move(i: number, by: number) {
  const [row] = rows.value.splice(i, 1);
  rows.value.splice(i + by, 0, row!);
}

// Rows copied from a spreadsheet fill the cells from here on.
function paste(event: ClipboardEvent, row: number, column: number) {
  const text = event.clipboardData?.getData("text/plain").replace(/\r/g, "").replace(/\n+$/, "") ?? "";
  if (!/[\n\t]/.test(text)) return;
  event.preventDefault();
  text.split("\n").forEach((line, i) => {
    if (row + i >= max.value) return;
    rows.value[row + i] ??= empty();
    line.split("\t").forEach((cell, k) => {
      const target = texts.value[column + k];
      if (target) rows.value[row + i]![target.key] = cell.trim().slice(0, target.max);
    });
  });
}
</script>

<template>
  <div>
    <div v-if="texts.length > 1 && rows.length" class="mb-1 flex gap-1.5 pe-9 text-xs text-muted" aria-hidden="true">
      <span v-for="column in columns" :key="column.key" :class="column.type === 'image' ? 'w-8 shrink-0' : column.wide ? 'min-w-0 flex-[2]' : 'min-w-0 flex-1'">
        {{ column.type === "image" ? "" : column.label }}
      </span>
    </div>
    <ol ref="list" class="space-y-1.5">
      <li v-for="(row, i) in rows" :key="i" class="flex items-center gap-1.5">
        <template v-for="column in columns" :key="column.key">
          <PhotoField v-if="column.type === 'image'" v-model="row[column.key]!" small :label="`${column.label} ${i + 1}`" />
          <UInput
            v-else
            :model-value="row[column.key] ?? ''"
            :maxlength="column.max"
            :aria-label="`${column.label} ${i + 1}`"
            :class="column.wide ? 'min-w-0 flex-[2]' : 'min-w-0 flex-1'"
            @update:model-value="row[column.key] = String($event)"
            @keydown.enter.prevent="add(i)"
            @paste="paste($event, i, texts.indexOf(column))"
          />
        </template>
        <UDropdownMenu
          :items="[
            { label: 'Move up', icon: 'i-lucide-arrow-up', disabled: i === 0, onSelect: () => move(i, -1) },
            { label: 'Move down', icon: 'i-lucide-arrow-down', disabled: i === rows.length - 1, onSelect: () => move(i, 1) },
            { label: 'Remove', icon: 'i-lucide-trash-2', color: 'error', onSelect: () => remove(i) },
          ]"
        >
          <UButton icon="i-lucide-ellipsis-vertical" color="neutral" variant="ghost" size="xs" :aria-label="`More for row ${i + 1}`" />
        </UDropdownMenu>
      </li>
    </ol>
    <UButton v-if="rows.length < max" label="Add row" icon="i-lucide-plus" color="neutral" variant="soft" size="sm" class="mt-2" @click="add()" />
  </div>
</template>
