<script setup lang="ts">
import { ref } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '~/components/ui/alert-dialog'
import { Button } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { changeTeamAction, deleteTeamDialog, teamNotSent } from '~/lib/words/teams'

/**
 * The alert dialog that asks before a team is deleted, and says who loses what: the roles it gave end with it. `Keep it`
 * takes the focus first, as `ArchiveDialog`'s `Cancel` does. The dialog closes once the team is deleted and never before,
 * so that a refusal stays in it.
 */
const props = defineProps<{ slug: string, name: string, people: number, projects: number }>()
const emit = defineEmits<{ deleted: [] }>()
const open = defineModel<boolean>('open', { default: false })

const session = useSession()
const refusal = ref('')
const busy = ref(false)

async function confirm() {
  busy.value = true
  refusal.value = ''
  try {
    await api.DELETE('/v1/teams/{team}', { params: { path: { team: props.slug } } })
    open.value = false
    emit('deleted')
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error, { role: session.role(), action: changeTeamAction, can: rolesWith('members.write') }) : failureWords(teamNotSent, error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AlertDialog v-model:open="open" @update:open="refusal = ''">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle><ShownText :text="deleteTeamDialog.title(name)" /></AlertDialogTitle>
        <AlertDialogDescription>{{ deleteTeamDialog.body(people, projects) }}</AlertDialogDescription>
      </AlertDialogHeader>
      <p v-if="refusal" role="alert" class="text-destructive text-sm">
        <ShownText :text="refusal" />
      </p>
      <AlertDialogFooter>
        <AlertDialogCancel>{{ deleteTeamDialog.cancel }}</AlertDialogCancel>
        <Button type="button" variant="destructive" :busy="busy" @click="confirm">
          {{ deleteTeamDialog.confirm }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
