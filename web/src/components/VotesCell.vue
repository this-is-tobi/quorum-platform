<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { votesWords } from '~/lib/words/votes'

/** The `Votes` column of the queue: how the panel voted, the dissenting lenses and the failed votes. */
const props = defineProps<{ votes: components['schemas']['Votes'] }>()
const words = computed(() => votesWords(props.votes))
</script>

<template>
  <ShownText :text="words" />
</template>
