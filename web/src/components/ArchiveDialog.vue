<script setup lang="ts">
import type { components } from '~/types/api'
import { ref } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { useArchiving } from '~/composables/useArchiving'
import { ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { archiveDialog } from '~/lib/words/projects'

/**
 * The alert dialog that asks before a project is archived (the design's 5.2), shared by the projects page's row menu
 * and the settings page's archive card. `Cancel` takes the focus first, as Reka gives it; `Archive` archives, closes
 * and leaves the toast with its `Undo` to `useArchiving`. A refusal stays in the dialog, as the text it is. Where the
 * focus goes when it closes is the page's to say (`closeAutoFocus`): a question asked from a menu has no trigger to return to.
 */
const props = defineProps<{ project: components['schemas']['Project'] }>()
const emit = defineEmits<{ archived: [], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const { archive } = useArchiving()
const refusal = ref('')
const busy = ref(false)

// The dialog closes once the project is archived, never before: a refusal keeps it open, which is why `Archive` is a
// button of its own and not the alert dialog's action, which closes it at once.
async function confirm() {
  busy.value = true
  refusal.value = ''
  try {
    await archive(props.project)
    open.value = false
    emit('archived')
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AlertDialog v-model:open="open" @update:open="refusal = ''">
    <AlertDialogContent @close-auto-focus="emit('closeAutoFocus', $event)">
      <AlertDialogHeader>
        <AlertDialogTitle><ShownText :text="archiveDialog.title(project.name)" /></AlertDialogTitle>
        <AlertDialogDescription>{{ archiveDialog.description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <p v-if="refusal" role="alert" class="text-destructive text-sm">
        <ShownText :text="refusal" />
      </p>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ archiveDialog.cancel }}</AlertDialogCancel>
        <Button type="button" variant="destructive" :disabled="busy" @click="confirm">
          {{ archiveDialog.confirm }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
