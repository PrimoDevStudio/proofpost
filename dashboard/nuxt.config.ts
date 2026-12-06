export default defineNuxtConfig({
  compatibilityDate: '2026-01-01',
  ssr: false,
  devtools: { enabled: false },
  css: [
    '@fontsource/bricolage-grotesque/500.css',
    '@fontsource/bricolage-grotesque/600.css',
    '@fontsource/bricolage-grotesque/700.css',
    '@fontsource/inter/400.css',
    '@fontsource/inter/500.css',
    '@fontsource/inter/600.css',
    '~/assets/main.css',
  ],
  app: {
    head: {
      title: 'ProofPost',
      htmlAttrs: { lang: 'en' },
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1' }],
      link: [
        { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
        { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      ],
    },
  },
  // During `nuxt dev`, send API calls to a local server.
  nitro: {
    devProxy: {
      '/api': { target: 'http://localhost:8080/api', changeOrigin: true },
      '/media': { target: 'http://localhost:8080/media', changeOrigin: true },
      '/embed.js': { target: 'http://localhost:8080/embed.js', changeOrigin: true },
      '/w': { target: 'http://localhost:8080/w', changeOrigin: true },
    },
  },
})
