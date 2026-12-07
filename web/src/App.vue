<script setup lang="ts">
import { ConfigProvider } from 'reka-ui'
import { computed } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import ChartPatterns from '~/components/ChartPatterns.vue'
import ShownText from '~/components/ShownText.vue'
import { Toaster } from '~/components/ui/sonner'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import AppShell from '~/layouts/AppShell.vue'
import BareLayout from '~/layouts/BareLayout.vue'

/**
 * The app: the layout the route names (`meta.layout`), the page in it, or in the page's place what the
 * platform said when it did not load; the toasts; the chart patterns, once; and the polite live region that
 * says what a display choice did to a screen reader.
 */
const route = useRoute()
const session = useSession()
const { message } = useAnnouncer()

// Nothing is drawn until the first navigation has settled on a route that names its layout.
const layout = computed(() => route.meta.layout === 'app' ? AppShell : route.meta.layout === 'bare' ? BareLayout : undefined)

// Reka's Select, and the kit's Combobox, render a <style> element, which the policy lets run only with
// the page's nonce. Vite's runtime reads the nonce from the meta tag it writes, for
// the tags it adds; Reka is handed it here, once, for its own.
const nonce = (document.querySelector('meta[property="csp-nonce"]') as HTMLMetaElement | null)?.nonce
</script>

<template>
  <ConfigProvider :nonce="nonce">
    <ChartPatterns />
    <component :is="layout" v-if="layout">
      <p v-if="session.failure.value" role="alert" class="mx-auto max-w-2xl py-8">
        <ShownText :text="session.failure.value" />
      </p>
      <RouterView v-else />
    </component>
    <div role="status" class="sr-only">
      {{ message }}
    </div>
    <Toaster position="bottom-right" />
  </ConfigProvider>
</template>
