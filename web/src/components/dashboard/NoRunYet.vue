<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { freeSeats, pageRoom } from '~/lib/seats'
import { addCiStep, emptyDescription, findingsCaption, firstRunTitle, uploadResult } from '~/lib/words/dashboard'
import { emptySeatsLabel } from '~/lib/words/seats'
import { ciAnchor } from '~/lib/words/shell'
import HeroLayout from './HeroLayout.vue'

/**
 * The head of a project's dashboard while no run has reached it: every seat free, what it waits for, and the ways to
 * send a result that the person has. A step to CI is set on a card of the settings, which the address opens at.
 */
const props = defineProps<{ project: string, name: string, mayUpload: boolean, mayAddCi: boolean }>()

const seating = freeSeats(31, pageRoom)
const empty = computed(() => emptyDescription(props.name, props.mayAddCi))
const ciSettings = computed(() => ({ name: 'project-settings', params: { project: props.project }, hash: `#${ciAnchor}` }))
</script>

<template>
  <HeroLayout :seating="seating" :label="emptySeatsLabel" figure="0">
    <template #caption>
      {{ findingsCaption }}
    </template>

    <h1 class="qp-title text-balance">
      {{ firstRunTitle }}
    </h1>
    <p class="mt-3.5 max-w-[46ch] text-base text-muted-foreground wrap-anywhere">
      <ShownText :text="empty.before" /><code class="font-mono text-[0.9375rem] whitespace-nowrap">{{ empty.code }}</code>{{ empty.after }}
    </p>
    <div v-if="mayUpload || mayAddCi" class="mt-5.5 flex flex-wrap gap-2.5">
      <Button v-if="mayUpload" as-child>
        <RouterLink :to="{ name: 'upload', params: { project } }">
          {{ uploadResult }}
        </RouterLink>
      </Button>
      <Button v-if="mayAddCi" as-child variant="outline">
        <RouterLink :to="ciSettings">
          {{ addCiStep }}
        </RouterLink>
      </Button>
    </div>
  </HeroLayout>
</template>
