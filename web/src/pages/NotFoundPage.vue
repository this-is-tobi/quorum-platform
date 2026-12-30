<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { goToProjects, nothingAtThisAddress } from '~/lib/words/shell'

/**
 * What the shell shows for an address no route owns (Decision 17): the address that was asked for, as the text
 * it is, since a person typed it or a link carried it, and the way back to the projects page. The route catches
 * every path, whole, so a path holding a hidden character is drawn with its labels.
 */
const route = useRoute()

const path = computed(() => `/${[route.params.path ?? []].flat().join('/')}`)
</script>

<template>
  <section class="flex flex-col items-center pt-[min(5.25rem,9vh)] pb-10 text-center">
    <h1 class="qp-title wrap-anywhere">
      {{ nothingAtThisAddress }}
    </h1>
    <p class="mt-3 max-w-full font-mono text-base text-muted-foreground wrap-anywhere">
      <ShownText :text="path" />
    </p>
    <Button as-child size="xl" class="mt-6.5 max-w-full">
      <RouterLink :to="{ name: 'projects' }">
        {{ goToProjects }}
      </RouterLink>
    </Button>
  </section>
</template>
