<script setup lang="ts">
import type { Component } from 'vue'
import type { BadgeTone } from '~/components/ui/badge'
import type { components } from '~/types/api'
import { CircleAlert, CircleDashed, CircleSlash, ShieldCheck } from '@lucide/vue'
import { computed } from 'vue'
import { Badge } from '~/components/ui/badge'
import { judgementWords } from '~/lib/words/judgement'

/**
 * A judgement as a badge (the design's 3.2): an outline badge with the judgement's icon in its colour and the words in
 * the text colour, so that the words carry the meaning and meet text contrast in every theme. A resolved finding says so
 * after the judgement. A judgement a later version adds is worded by its own value, with the undecided icon.
 */
const props = defineProps<{
  judgement: components['schemas']['JudgementState']
  lifecycle: string
}>()

const looks: Record<string, { icon: Component, tone: BadgeTone }> = {
  undecided: { icon: CircleDashed, tone: 'undecided' },
  true: { icon: CircleAlert, tone: 'true' },
  'not-exploitable': { icon: ShieldCheck, tone: 'not-exploitable' },
  false: { icon: CircleSlash, tone: 'false' },
}

const look = computed(() => (Object.hasOwn(looks, props.judgement.value) ? looks[props.judgement.value] : undefined) ?? looks.undecided!)
</script>

<template>
  <Badge variant="judgement" :tone="look.tone">
    <component :is="look.icon" aria-hidden="true" />
    {{ judgementWords(judgement, lifecycle) }}
  </Badge>
</template>
