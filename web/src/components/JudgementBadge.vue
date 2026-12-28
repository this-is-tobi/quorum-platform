<script setup lang="ts">
import type { components } from '~/types/api'
import StateMark from '~/components/marks/StateMark.vue'
import { Badge } from '~/components/ui/badge'
import { judgementWords } from '~/lib/words/judgement'

/**
 * A judgement as a badge: an outline pill with the judgement's mark and the words in the text colour, so that the words
 * carry the meaning and meet text contrast in every theme. A resolved finding says so after the judgement. A judgement
 * a later version adds is worded by its own value, with the undecided mark.
 */
defineProps<{
  judgement: components['schemas']['JudgementState']
  lifecycle: string
}>()
</script>

<template>
  <Badge variant="judgement">
    <StateMark :judgement="judgement.value" :size="14" />
    {{ judgementWords(judgement, lifecycle) }}
  </Badge>
</template>
