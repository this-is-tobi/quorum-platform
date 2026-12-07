<script setup lang="ts">
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useProjects } from '~/composables/useProjects'
import { projectsFailed, reloadLabel } from '~/lib/words/shell'

/**
 * What the shell and every page that needs the list of projects say when it did not load (Decision 16): the
 * problem's title in the one sentence, and a `Reload` that asks for the list again. The title is the platform's
 * text, drawn through `ShownText`.
 */
defineProps<{ title: string }>()

const { reload } = useProjects()
</script>

<template>
  <div role="alert" class="flex flex-col items-start gap-2">
    <p><ShownText :text="projectsFailed(title)" /></p>
    <Button type="button" variant="outline" size="sm" @click="reload()">
      {{ reloadLabel }}
    </Button>
  </div>
</template>
