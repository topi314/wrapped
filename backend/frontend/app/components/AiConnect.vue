<script setup lang="ts">
// One button per AI app, the most used first. Each opens the few steps to connect it to the MCP server of this site, with
// buttons that lead right to the page where it is added. Those that can't be told the address by a link copy it first.

interface Action {
  label: string;
  to: string;
  icon: string;
  // copy copies the address before the page opens.
  copy?: boolean;
}

interface App {
  key: string;
  label: string;
  // logo is an icon, with the color of the brand in logoClass.
  logo: string;
  logoClass?: string;
  steps: string[];
  // setup is the button of the first step, chat the one at the bottom.
  setup?: Action;
  chat?: Action;
  // more is a second way to use the same app.
  more?: { title: string; text: string; copy: { label: string; value: string } };
}

// message is what "Start a chat" sends, for example about one wrapped.
const { message = "Help me make a wrapped with the Wrapped connector. First ask me what it should be about." } = defineProps<{ message?: string }>();

const toast = useToast();
const mcpURL = ref("");
onMounted(() => (mcpURL.value = `${window.location.origin}/mcp`));

const ask = "Then ask it for help, like \"turn these notes into a wrapped\". You get a link where you watch the slides appear.";

const apps = computed<App[]>(() => {
  const url = mcpURL.value;
  const open = (name: string, to: string): Action => ({ label: `Open ${name}`, icon: "i-lucide-external-link", to, copy: true });
  const chat = (to: string): Action => ({ label: "Start a chat", icon: "i-lucide-message-circle", to });
  return [
    {
      key: "chatgpt",
      label: "ChatGPT",
      logo: "i-simple-icons-openai",
      steps: [
        "Open the plugins of ChatGPT. The button copies the address too.",
        "Click +, then Add custom MCP server, and paste the address without authentication. This needs a paid plan.",
        ask,
      ],
      setup: open("ChatGPT", "https://chatgpt.com/plugins"),
      chat: chat(`https://chatgpt.com/?q=${encodeURIComponent(message)}`),
    },
    {
      key: "gemini",
      label: "Gemini",
      logo: "i-simple-icons-googlegemini",
      logoClass: "text-[#8e75b2]",
      steps: [
        "Open Gemini on the web. The button copies the address too.",
        "Go to Settings, then Connected Apps, and add a custom app with the address. If Connected Apps is missing, open Personal Intelligence first.",
        `It works in the phone app too then. ${ask}`,
      ],
      setup: open("Gemini", "https://gemini.google.com/app"),
      // Gemini takes no first message in its link.
      chat: chat("https://gemini.google.com/app"),
    },
    {
      key: "claude",
      label: "Claude",
      logo: "i-simple-icons-claude",
      logoClass: "text-[#d97757]",
      steps: ["Add it to Claude. Its form for connectors opens with everything filled in.", "Click Add. There is no login.", ask],
      setup: { label: "Add to Claude", icon: "i-lucide-plug", to: `https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Wrapped&connectorUrl=${encodeURIComponent(url)}` },
      chat: chat(`https://claude.ai/new?q=${encodeURIComponent(message)}`),
      more: {
        title: "Using Claude Code?",
        text: "Run this in a terminal and start a new session. --scope user makes it work in every folder.",
        copy: { label: "Command", value: `claude mcp add --scope user --transport http wrapped ${url}` },
      },
    },
    {
      key: "grok",
      label: "Grok",
      logo: "i-lucide-bot",
      steps: ["Open the connectors of Grok. The button copies the address too.", "Click New Connector, then Custom, and paste the address.", ask],
      setup: open("Grok", "https://grok.com/connectors"),
      chat: chat(`https://grok.com/?q=${encodeURIComponent(message)}`),
    },
    {
      key: "perplexity",
      label: "Perplexity",
      logo: "i-simple-icons-perplexity",
      logoClass: "text-[#20b8cd]",
      steps: [
        "Open Perplexity. The button copies the address too.",
        "Click Plugins in the sidebar, then Add custom, Add MCP connector and Remote, and paste the address. This needs a paid plan.",
        ask,
      ],
      setup: open("Perplexity", "https://www.perplexity.ai/"),
      chat: chat(`https://www.perplexity.ai/search?q=${encodeURIComponent(message)}`),
    },
    {
      key: "lechat",
      label: "Le Chat",
      logo: "i-simple-icons-mistralai",
      logoClass: "text-[#fa520f]",
      steps: [
        "Open the connectors of Le Chat. The button copies the address too.",
        "Add a connector, switch to Custom MCP Connector, name it wrapped and paste the address.",
        ask,
      ],
      setup: open("Le Chat", "https://chat.mistral.ai/connections"),
      chat: chat(`https://chat.mistral.ai/chat?q=${encodeURIComponent(message)}`),
    },
    {
      key: "cursor",
      label: "Cursor",
      logo: "i-simple-icons-cursor",
      steps: ["Add it to Cursor. Cursor opens and asks whether to install Wrapped.", "Confirm it.", ask],
      setup: { label: "Add to Cursor", icon: "i-lucide-plug", to: `cursor://anysphere.cursor-deeplink/mcp/install?name=wrapped&config=${encodeURIComponent(btoa(JSON.stringify({ url })))}` },
    },
    {
      key: "vscode",
      label: "VS Code",
      logo: "i-simple-icons-visualstudiocode",
      logoClass: "text-[#3ea6f0]",
      steps: ["Add it to VS Code. VS Code opens and asks whether to install Wrapped.", "Confirm it, then use the chat in agent mode.", ask],
      setup: { label: "Add to VS Code", icon: "i-lucide-plug", to: `vscode:mcp/install?${encodeURIComponent(JSON.stringify({ name: "wrapped", type: "http", url }))}` },
    },
    {
      key: "other",
      label: "Other apps",
      logo: "i-lucide-ellipsis",
      steps: ["In your app's settings, add the address above as a connector or MCP server. It needs no login or key.", ask],
    },
  ];
});

const openKey = ref("");
const open = computed(() => apps.value.find((app) => app.key === openKey.value));

// run follows a button. The address is copied first, while this page still has the focus.
function run(action: Action) {
  if (action.copy) {
    navigator.clipboard.writeText(mcpURL.value).then(
      () => toast.add({ title: "Address copied", description: "Paste it where the steps say.", icon: "i-lucide-clipboard-check" }),
      () => toast.add({ title: "The address couldn't be copied", description: "Copy it from the steps instead.", color: "warning" }),
    );
  }
  window.open(action.to, action.to.startsWith("http") ? "_blank" : "_self", "noreferrer");
}
</script>

<template>
  <div>
    <div class="flex flex-wrap gap-2">
      <UButton
        v-for="app in apps"
        :key="app.key"
        :label="app.label"
        :icon="app.logo"
        :ui="{ leadingIcon: app.logoClass }"
        color="neutral"
        variant="soft"
        size="lg"
        @click="openKey = app.key"
      />
    </div>

    <UModal :open="!!open" :title="open ? `Use it with ${open.label}` : ''" description="Set it up once, then ask for help whenever you like." @update:open="openKey = $event ? openKey : ''">
      <template #body>
        <div v-if="open" class="space-y-4">
          <CopyField :value="mcpURL" label="Address" />
          <ol class="list-decimal space-y-2 ps-5 text-sm">
            <li v-for="(step, i) in open.steps" :key="step">
              {{ step }}
              <UButton v-if="i === 0 && open.setup" :label="open.setup.label" :icon="open.setup.icon" color="neutral" variant="soft" size="sm" class="mt-2 flex w-fit" @click="run(open.setup)" />
            </li>
          </ol>
          <div v-if="open.more" class="space-y-2 border-t border-default pt-4 text-sm">
            <h3 class="font-semibold">{{ open.more.title }}</h3>
            <p class="text-muted">{{ open.more.text }}</p>
            <CopyField :value="open.more.copy.value" :label="open.more.copy.label" />
          </div>
        </div>
      </template>
      <template v-if="open?.chat" #footer>
        <div class="flex w-full justify-end">
          <UButton :label="open.chat.label" :icon="open.chat.icon" @click="run(open.chat)" />
        </div>
      </template>
    </UModal>
  </div>
</template>
