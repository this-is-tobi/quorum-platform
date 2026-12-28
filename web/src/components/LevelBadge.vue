<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import { levelWords } from '~/lib/words/finding'

/**
 * A level as the queue draws it: its word alone, since a level is the panel's confidence and wears no severity colour
 * or sign; a finding the panel did not keep has none, and reads a dash in secondary text.
 */
const props = defineProps<Pick<components['schemas']['FindingRow'], 'list' | 'level'>>()

const words = computed(() => levelWords(props))
</script>

<template>
  <span class="whitespace-nowrap" :class="words === '—' && 'text-muted-foreground'">{{ words }}</span>
</template>
