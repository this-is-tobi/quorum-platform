<script setup lang="ts">
import { useId } from 'vue'
import ExportFiles from '~/components/ExportFiles.vue'
import ShownText from '~/components/ShownText.vue'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { exportWords as words } from '~/lib/words/exports'

/**
 * The dialog of a project's exports: the files that leave the platform, what each holds and leaves out, and a button for each. Its
 * parts are drawn while it is open alone, so the counts are read each time it opens. Where the focus goes when it closes is the
 * page's to say (`closeAutoFocus`).
 */
defineProps<{ project: string, name: string }>()
const emit = defineEmits<{ closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const id = useId()
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="`${id}-what`" class="max-h-[calc(100dvh-2rem)] overflow-y-auto" @close-auto-focus="emit('closeAutoFocus', $event)">
      <DialogHeader>
        <DialogTitle><ShownText :text="words.title(name)" /></DialogTitle>
        <DialogDescription :id="`${id}-what`">
          {{ words.what }}
        </DialogDescription>
      </DialogHeader>
      <ExportFiles :project="project" />
    </DialogContent>
  </Dialog>
</template>
