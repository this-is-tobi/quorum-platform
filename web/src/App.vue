<script setup lang="ts">
import { ConfigProvider } from 'reka-ui'
import { computed, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import ChartPatterns from '~/components/ChartPatterns.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Toaster } from '~/components/ui/sonner'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { isOwnAddress, loadAfresh, usePageFailure } from '~/composables/usePageFailure'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { usePageToasts } from '~/composables/useToast'
import AppShell from '~/layouts/AppShell.vue'
import BareLayout from '~/layouts/BareLayout.vue'
import { onStepUpRequired } from '~/lib/api'
import { loadStepUpDialog } from '~/lib/step-up-dialog'
import { goToProjects, pageFailed, pageFailedOffSite, reloadLabel, stepUpDialogName } from '~/lib/words/shell'

/**
 * The app: the layout the route names (`meta.layout`), the page in it, or in the page's place what the
 * platform said when it did not load, or that the page's code did not load twice; the toasts; the chart
 * patterns and the dialog that asks a person to confirm it is them, once each; for a page that did not load at an address off this
 * site, no reload but the way back to the projects page; and the polite live region that says what a display choice did to a screen reader.
 */
const route = useRoute()
const session = useSession()
const { message } = useAnnouncer()
const { failure: pageFailure } = usePageFailure()

// The dialog's code is read when an act first needs it. Until it is there the question is not open, and the act is not done.
const { ask, asking, backToControl } = useStepUp()
const toasts = usePageToasts()
const stepUp = useOnDemandDialog(stepUpDialogName, loadStepUpDialog, toasts)
onStepUpRequired(ask)
watch(asking, (asked) => {
  if (asked && stepUp.loaded.value === undefined) {
    asking.value = false
    void stepUp.ask(() => {
      asking.value = true
    }, backToControl)
  }
})
watch(() => route.fullPath, () => {
  stepUp.cancel()
  toasts.forget()
})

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

// Reka's viewports (a Select's, a Combobox's, a ScrollArea's) render a <style> element, which the policy lets run
// only with the page's nonce. No part in use draws one today (every select is the native one, the project switcher is a
// Popover over a Listbox); Reka is handed the nonce here, once, so that a part added later draws it with the nonce.
// Vite's runtime reads the nonce from the meta tag it writes, for the tags it adds.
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
        <template v-if="isOwnAddress(pageFailure.address)">
          <p>{{ pageFailed }}</p>
          <Button type="button" variant="outline" size="sm" @click="reload(pageFailure.address)">
            {{ reloadLabel }}
          </Button>
        </template>
        <template v-else>
          <p>{{ pageFailedOffSite }}</p>
          <Button as-child variant="outline" size="sm">
            <RouterLink :to="{ name: 'projects' }">
              {{ goToProjects }}
            </RouterLink>
          </Button>
        </template>
      </div>
      <RouterView v-else />
    </component>
    <div role="status" class="sr-only">
      {{ message }}
    </div>
    <component :is="stepUp.loaded.value" v-if="stepUp.loaded.value" />
    <Toaster position="bottom-right" />
  </ConfigProvider>
</template>
