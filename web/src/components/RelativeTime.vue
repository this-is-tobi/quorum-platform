<script setup lang="ts">
import { useNow } from '~/composables/useNow'
import { isTime, localDateTime, relativeTime } from '~/lib/words/values'

/**
 * A moment as a person says it (`5m ago`, `yesterday`, then the date), in a `<time>` whose native title holds
 * the date, the time and the zone, as GitHub's relative times do: a title is no tab stop, so no time adds one.
 * Every relative time a page draws is this component's. `now` is the moment it counts from, the shared clock
 * (`useNow`, which moves on every minute) when none is given, and `words` says it in other words than those above.
 */
const props = withDefaults(defineProps<{ at: string | Date, now?: Date, words?: (at: string | Date, now: Date) => string }>(), { now: undefined, words: relativeTime })
const clock = useNow()
</script>

<template>
  <time :datetime="isTime(props.at) ? new Date(props.at).toISOString() : undefined" :title="localDateTime(props.at) || undefined">{{ props.words(props.at, props.now ?? clock) }}</time>
</template>
