<script setup lang="ts">
// A report of a shared wrapped. It is sent as an email from the reporter's own mail app, so this site stores nothing of
// it. ?link= fills in the link, for example from a shared wrapped. email is contact_email of the config.
const { email } = defineProps<{ email: string }>();
const REASONS = [
  { value: "me", label: "It shows me, or a picture of me, without my consent" },
  { value: "copyright", label: "It uses my music, pictures or other work" },
  { value: "harmful", label: "It is hurtful, hateful or illegal" },
  { value: "other", label: "Something else" },
];

const route = useRoute();
const link = ref(typeof route.query.link === "string" ? route.query.link : "");
const reason = ref("me");
const custom = ref("");
// Only links to wrappeds of this site, like https://wrapped.topi.wtf/s/AbC23dEf45.
const origin = ref("https://wrapped.topi.wtf");
onMounted(() => (origin.value = window.location.origin));
const linkPattern = computed(() => `${origin.value.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&")}/s/[A-Za-z0-9]{10}/?`);
const details = ref("");
// Errors are shown like :user-invalid does, only after a field was touched or a send was tried. aria-invalid follows it.
const invalid = reactive({ link: false, custom: false });

function check(field: keyof typeof invalid, event: Event) {
  invalid[field] = (event.target as HTMLInputElement).matches(":user-invalid");
}

function send() {
  const label = reason.value === "other" ? custom.value.trim() : REASONS.find((r) => r.value === reason.value)!.label;
  const lines = [`Reason: ${label}`, "", details.value.trim() || "(no details)", ""];
  if (link.value.trim()) lines.unshift(`Link: ${link.value.trim()}`);
  const body = lines.join("\n");
  window.location.href = `mailto:${email}?subject=${encodeURIComponent("Takedown request")}&body=${encodeURIComponent(body)}`;
}
</script>

<template>
  <form class="report space-y-4 rounded-xl border border-default bg-muted p-4" @submit.prevent="send">
    <div class="field space-y-1">
      <label for="report-link" class="text-sm font-medium">Link to the wrapped, if there is one</label>
      <UInput
        id="report-link"
        v-model="link"
        type="url"
        :aria-invalid="invalid.link"
        :aria-describedby="invalid.link ? 'report-link-error' : undefined"
        :pattern="linkPattern"
        :placeholder="`${origin}/s/…`"
        class="w-full"
        @blur="check('link', $event)"
        @input="invalid.link && check('link', $event)"
        @invalid="invalid.link = true"
      />
      <p id="report-link-error" class="error-msg text-sm text-error">
        <UIcon name="i-lucide-circle-alert" class="me-1 inline size-4 align-text-bottom" /><span class="sr-only">Error: </span>
        Paste the link of a wrapped on this site, like {{ origin }}/s/…
      </p>
    </div>
    <UFormField label="What's wrong">
      <USelect v-model="reason" :items="REASONS" class="w-full" />
    </UFormField>
    <div v-if="reason === 'other'" class="field space-y-1">
      <label for="report-reason" class="text-sm font-medium">The reason <span aria-hidden="true">*</span></label>
      <UInput
        id="report-reason"
        v-model="custom"
        required
        maxlength="200"
        :aria-invalid="invalid.custom"
        :aria-describedby="invalid.custom ? 'report-reason-error' : undefined"
        class="w-full"
        @blur="check('custom', $event)"
        @input="invalid.custom && check('custom', $event)"
        @invalid="invalid.custom = true"
      />
      <p id="report-reason-error" class="error-msg text-sm text-error">
        <UIcon name="i-lucide-circle-alert" class="me-1 inline size-4 align-text-bottom" /><span class="sr-only">Error: </span>
        Write in a few words what's wrong.
      </p>
    </div>
    <UFormField label="Anything else we should know">
      <UTextarea v-model="details" :rows="3" autoresize class="w-full" placeholder="Which slide, which picture, who you are…" />
    </UFormField>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-xs text-muted">This opens your email app with everything filled in, ready to send to {{ email }}.</p>
      <UButton type="submit" label="Write the email" icon="i-lucide-mail" />
    </div>
  </form>
</template>

<style scoped>
.error-msg {
  display: none;
}

/* The input sits inside the wrapper of UInput, so its parent field shows the error. */
.field:has(input:user-invalid) .error-msg {
  display: block;
}

.field :deep(input:user-invalid) {
  box-shadow: inset 0 0 0 2px var(--ui-error);
}
</style>
