<script setup lang="ts">
import AddProjectForm from '~/components/AddProjectForm.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { useToast } from '~/composables/useToast'
import { shownText } from '~/lib/shown-text'
import { addedToast, addForm } from '~/lib/words/projects'

/**
 * The dialog that adds a project (the design's 5.2), for an admin: the form the first run draws too. On success the
 * dialog closes and says `Added <project>.`, and the form goes to the project's dashboard once the shell's list holds
 * the project. The form is drawn only while the dialog is open, so the fields of an earlier opening are never the next one's.
 * Where the focus goes when it closes is the page's to say (`closeAutoFocus`): an address opens it too, which has no control
 * to return to.
 */
const emit = defineEmits<{ added: [project: { slug: string, name: string }], closeAutoFocus: [event: Event] }>()
const open = defineModel<boolean>('open', { default: false })

const { say } = useToast()

function added(project: { slug: string, name: string }) {
  open.value = false
  say(shownText(addedToast(project.name)))
  emit('added', project)
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="undefined" @close-auto-focus="emit('closeAutoFocus', $event)">
      <DialogHeader>
        <DialogTitle>{{ addForm.title }}</DialogTitle>
      </DialogHeader>
      <AddProjectForm @added="added">
        <template #actions>
          <Button type="button" variant="outline" @click="open = false">
            {{ addForm.cancel }}
          </Button>
        </template>
      </AddProjectForm>
    </DialogContent>
  </Dialog>
</template>
