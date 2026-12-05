<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { historyLine } from '~/lib/words/history'

/** A finding's history on one line, each run's word for it, with a path or a scanner's name drawn as the text it is. */
const props = defineProps<{ items: components['schemas']['HistoryItem'][] }>()
const words = computed(() => historyLine(props.items))
</script>

<template>
  <ShownText :text="words" />
</template>
