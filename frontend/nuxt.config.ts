// The website is a static single page app: `nuxt generate` builds it into .output/public,
// which the Go backend embeds and serves next to its API (see embed.go).
const backend = process.env.WRAPPED_BACKEND_URL || "http://127.0.0.1:8080";

const description = "Make a wrapped about anything: pick a design, add your slides and music, then share it as a link or a video.";

export default defineNuxtConfig({
  ssr: false,
  // The same code builds the same files. Nuxt otherwise stamps a random build id into every page.
  buildId: "wrapped",
  experimental: {
    // The app manifest (_nuxt/builds/latest.json) checks for new deployments, which a static single page app doesn't
    // need. It would also be cached forever with the rest of _nuxt/.
    appManifest: false,
  },
  compatibilityDate: "2026-01-01",
  modules: ["@nuxt/ui"],
  css: ["~/assets/css/main.css"],
  devtools: { enabled: false },
  ui: {
    // The fonts ship in public/fonts, so builds don't download any.
    fonts: false,
  },
  icon: {
    // There is no Nitro server in a static build to serve icons from, so bundle the used ones. The dev server has one,
    // which serves icons as they are first used, so new icons show up without a restart.
    provider: process.env.NODE_ENV === "development" ? "server" : "none",
    // Off /api, which the dev server forwards to the backend.
    localApiEndpoint: "/_nuxt_icon",
    clientBundle: {
      // Also scan scripts, where the icons of the layouts are.
      scan: { globInclude: ["**/*.{vue,ts,js}"], globExclude: ["node_modules", ".nuxt", ".output", "dist"] },
      sizeLimitKb: 1024,
    },
  },
  // Light or dark, like the device. It switches along when the device does.
  colorMode: {
    preference: "system",
    fallback: "dark",
    // A new key, since the old one has "dark" stored from when the site was always dark.
    storageKey: "wrapped-theme",
  },
  hooks: {
    // The gallery is only for working on the designs.
    "pages:extend"(pages) {
      if (process.env.NODE_ENV === "production") {
        pages.splice(0, pages.length, ...pages.filter((page) => !page.path.startsWith("/dev/")));
      }
    },
  },
  nitro: {
    preset: "static",
    hooks: {
      // Nuxt writes the build time into each page as prerenderedAt, which a single page app doesn't use. Zeroing it
      // keeps builds of the same code identical.
      "prerender:generate"(route) {
        route.contents = route.contents?.replace(/("prerenderedAt":1,"serverRendered":2\},)\d+/, (_, head: string) => `${head}0`);
      },
    },
  },
  app: {
    head: {
      title: "Wrapped",
      htmlAttrs: { lang: "en" },
      meta: [
        { name: "viewport", content: "width=device-width, initial-scale=1, viewport-fit=cover" },
        { name: "theme-color", content: "#131218", media: "(prefers-color-scheme: dark)" },
        { name: "theme-color", content: "#ffffff", media: "(prefers-color-scheme: light)" },
        // The preview for chats and social media. On the page of a wrapped the backend puts its own there, see shares.go.
        { name: "description", content: description },
        { property: "og:type", content: "website" },
        { property: "og:title", content: "Wrapped" },
        { property: "og:description", content: description },
        { property: "og:url", content: "https://wrapped.topi.wtf" },
      ],
      link: [
        { rel: "icon", type: "image/png", sizes: "64x64", href: "/favicon.png" },
        { rel: "apple-touch-icon", sizes: "180x180", href: "/apple-touch-icon.png" },
      ],
    },
  },
  vite: {
    server: {
      // `npm run dev` talks to the Go backend for everything that isn't the website.
      proxy: {
        "/api": { target: backend, changeOrigin: false },
        "/mcp": { target: backend, changeOrigin: false },
      },
    },
  },
});
