<script setup lang="ts">
import { computed } from 'vue'
import AddProjectForm from '~/components/AddProjectForm.vue'
import HeroLayout from '~/components/dashboard/HeroLayout.vue'
import FirstSteps from '~/components/FirstSteps.vue'
import ShownText from '~/components/ShownText.vue'
import { useProjects } from '~/composables/useProjects'
import { freeSeats, pageRoom } from '~/lib/seats'
import { findingsCaption } from '~/lib/words/dashboard'
import { firstRunFoot, firstRunWords } from '~/lib/words/first-run'
import { emptySeatsLabel } from '~/lib/words/seats'

/**
 * The projects page while the organization has no project: every seat of a half circle free, what the platform is for,
 * and for an admin the three steps to a first judgement, with the repository form in the first. Anyone else is told that
 * an admin adds the first repository. Adding the project goes to its dashboard; until the page is left, the list holds
 * the project and the first step says it is done in place of the form. The releases of quorum the platform reads and
 * the person's sign-in close an admin's page.
 */
defineProps<{ isAdmin: boolean, quorum: { first: string, last: string }, signIn: string }>()
// True while a project is being added and the move to its dashboard is under way: the projects page keeps this until then.
const busy = defineModel<boolean>('busy', { default: false })

const projects = useProjects()
const added = computed(() => (projects.list.value?.length ?? 0) > 0)
const seating = freeSeats(31, pageRoom)
</script>

<template>
  <div class="flex flex-col gap-11">
    <HeroLayout :seating="seating" :label="emptySeatsLabel" figure="0">
      <template #caption>
        {{ findingsCaption }}
      </template>

      <h1 class="qp-title">
        {{ firstRunWords.title }}
      </h1>
      <p class="text-muted-foreground mt-3.5 max-w-[46ch] text-base">
        {{ firstRunWords.lead }}
        <template v-if="isAdmin">
          {{ firstRunWords.stepsLead }}
        </template>
      </p>
      <p v-if="!isAdmin" class="mt-3.5 max-w-[46ch] text-base">
        {{ firstRunWords.anyone }}
      </p>
    </HeroLayout>
    <div v-if="isAdmin">
      <FirstSteps :added="added">
        <AddProjectForm v-model:busy="busy" prefix="first" class="mt-4 max-w-130" />
      </FirstSteps>
      <p data-first-run-foot class="text-muted-foreground mt-3 text-sm">
        <ShownText :text="firstRunFoot(quorum.first, quorum.last, signIn)" />
      </p>
    </div>
  </div>
</template>
