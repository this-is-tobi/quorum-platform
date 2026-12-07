<script setup lang="ts">
import { ConfigProvider } from 'reka-ui'
import { computed } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import ChartPatterns from '~/components/ChartPatterns.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Toaster } from '~/components/ui/sonner'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { loadAfresh, usePageFailure } from '~/composables/usePageFailure'
import { useSession } from '~/composables/useSession'
import AppShell from '~/layouts/AppShell.vue'
import BareLayout from '~/layouts/BareLayout.vue'
import { pageFailed, reloadLabel } from '~/lib/words/shell'

/**
 * The app: the layout the route names (`meta.layout`), the page in it, or in the page's place what the
 * platform said when it did not load, or that the page's code did not load twice; the toasts; the chart
 * patterns, once; and the polite live region that says what a display choice did to a screen reader.
 */
const route = useRoute()
const session = useSession()
const { message } = useAnnouncer()
const { failure: pageFailure } = usePageFailure()

// Nothing is drawn until the first navigation has settled on a route that names its layout, unless a page failed
// to load: the frame of the page it was going to says so, never a blank one.
const layout = computed(() => {
  const named = pageFailure.value?.layout ?? route.meta.layout
  return named === 'app' ? AppShell : named === 'bare' ? BareLayout : undefined
})

// The page that did not load is asked for afresh: a reload of the address it was going to, which fails the
// same way, and says so, if its code is still not there. An address off this origin is never loaded.
function reload(address: string) {
  loadAfresh(address)
}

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
      <div v-else-if="pageFailure" role="alert" class="mx-auto flex max-w-2xl flex-col items-start gap-2 py-8">
        <p>{{ pageFailed }}</p>
        <Button type="button" variant="outline" size="sm" @click="reload(pageFailure.address)">
          {{ reloadLabel }}
        </Button>
      </div>
      <RouterView v-else />
    </component>
    <div role="status" class="sr-only">
      {{ message }}
    </div>
    <Toaster position="bottom-right" />
  </ConfigProvider>
</template>
