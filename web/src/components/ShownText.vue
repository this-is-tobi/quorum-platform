<script setup lang="ts">
import { shownText } from '~/lib/shown-text'

/**
 * The one component through which a result's or a person's text reaches the page
 * (Decision 29): text, never markup, with each character a person could not see
 * drawn as `<U+XXXX>`.
 */
defineProps<{ text: string }>()
</script>

<template>
  <span data-shown-text>{{ shownText(text) }}</span>
</template>
