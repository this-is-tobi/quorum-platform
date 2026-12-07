<script setup lang="ts">
import { localDateTime, relativeTime } from '~/lib/words/values'

/**
 * A moment as a person says it (`5m ago`, `yesterday`, then the date), in a `<time>` whose native title holds
 * the date, the time and the zone, as GitHub's relative times do: a title is no tab stop, so no time adds one.
 * Every relative time a page draws is this component's. `now` is the moment it counts from, the present when
 * none is given.
 */
const props = defineProps<{ at: string | Date, now?: Date }>()
</script>

<template>
  <time :datetime="new Date(props.at).toISOString()" :title="localDateTime(props.at)">{{ relativeTime(props.at, props.now ?? new Date()) }}</time>
</template>
