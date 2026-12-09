<script setup lang="ts">
import { computed } from 'vue'
import AddProjectForm from '~/components/AddProjectForm.vue'
import FirstSteps from '~/components/FirstSteps.vue'
import ShownText from '~/components/ShownText.vue'
import { useProjects } from '~/composables/useProjects'
import { firstRunFoot, firstRunWords } from '~/lib/words/first-run'

/**
 * The first run (the design's 5.11): while the organization has no project, an admin is shown the three steps to a first
 * triage with the repository form in the first, and anyone else who to ask. Adding the project goes to the project's
 * dashboard; until the page is left, the list holds the project and the first step says `Done` in place of the form. The releases of quorum the platform reads and the person's sign-in close the page.
 */
defineProps<{ isAdmin: boolean, quorum: { first: string, last: string }, signIn: string }>()
// True while a project is being added and the move to its dashboard is under way: the overview keeps this page until then.
const busy = defineModel<boolean>('busy', { default: false })

const projects = useProjects()
const added = computed(() => (projects.list.value?.length ?? 0) > 0)
</script>

<template>
  <div class="mx-auto flex max-w-4xl flex-col gap-6 py-4 sm:py-8">
    <template v-if="isAdmin">
      <div>
        <h1 class="text-2xl/8 font-semibold tracking-tight">
          {{ firstRunWords.title }}
        </h1>
        <p class="text-muted-foreground mt-1">
          {{ firstRunWords.line }}
        </p>
      </div>
      <FirstSteps :added="added">
        <AddProjectForm v-model:busy="busy" prefix="first" columns class="mt-4" />
      </FirstSteps>
      <p data-first-run-foot class="text-muted-foreground text-center text-sm">
        <ShownText :text="firstRunFoot(quorum.first, quorum.last, signIn)" />
      </p>
    </template>
    <h1 v-else class="text-2xl/8 font-semibold tracking-tight">
      {{ firstRunWords.anyone }}
    </h1>
  </div>
</template>
