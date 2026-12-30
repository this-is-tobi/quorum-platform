<script setup lang="ts">
import ShownText from '~/components/ShownText.vue'
import { afterSlashes } from '~/lib/repository'

/**
 * A path of a result, broken after its slashes: where its line has the room, a narrow one parts it between two names and
 * cuts none in two. It draws its parts in the line it stands in, with no element of its own.
 */
defineProps<{ text: string }>()
</script>

<template>
  <template v-for="(piece, at) in afterSlashes(text)" :key="at">
    <wbr v-if="at > 0">
    <ShownText :text="piece" />
  </template>
</template>
