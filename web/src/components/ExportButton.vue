<script setup lang="ts">
import { Download } from '@lucide/vue'
import { onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { Button } from '~/components/ui/button'
import { useOnDemandDialog } from '~/composables/useOnDemandDialog'
import { usePageToasts } from '~/composables/useToast'
import { loadExportDialog } from '~/lib/export-dialog'
import { exportWords as words } from '~/lib/words/exports'

/**
 * The way to a project's exports, for whoever holds `findings.export` there, which the page asks before it draws this. The dialog's
 * code is read at the first press. The focus comes back here when it closes.
 */
const props = defineProps<{ project: string, name: string }>()

const { fail, partly, dismiss } = usePageToasts()
const dialog = useOnDemandDialog(words.dialog, loadExportDialog, { fail, partly, dismiss })
const open = ref(false)
const button = useTemplateRef('button')

const focus = () => (button.value?.$el as HTMLElement | undefined)?.focus()

function ask() {
  void dialog.ask(() => {
    open.value = true
  }, focus)
}

function focusBack(event: Event) {
  event.preventDefault()
  focus()
}

// Another project's page is this one with another name: what was asked of the last is not of it.
watch(() => props.project, () => {
  dialog.cancel()
  open.value = false
})
onBeforeUnmount(() => dialog.cancel())
</script>

<template>
  <Button ref="button" type="button" variant="outline" aria-haspopup="dialog" @click="ask">
    <Download aria-hidden="true" />
    {{ words.open }}
  </Button>
  <component :is="dialog.loaded.value" v-if="dialog.loaded.value" v-model:open="open" :project="project" :name="name" @close-auto-focus="focusBack" />
</template>
