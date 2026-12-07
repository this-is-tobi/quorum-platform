<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Button } from '~/components/ui/button'
import { goToOverview, notFound } from '~/lib/words/shell'

/**
 * What the shell shows for an address no route owns (Decision 17): the address that was asked for, as the text
 * it is, since a person typed it or a link carried it, and the way back to the overview. The route catches
 * every path, whole, so a path holding a hidden character is drawn with its labels.
 */
const route = useRoute()

const path = computed(() => `/${[route.params.path ?? []].flat().join('/')}`)
</script>

<template>
  <section class="mx-auto max-w-2xl py-8">
    <h1 class="text-2xl font-semibold wrap-anywhere">
      {{ notFound(path) }}
    </h1>
    <div class="mt-4">
      <Button as-child>
        <RouterLink :to="{ name: 'overview' }">
          {{ goToOverview }}
        </RouterLink>
      </Button>
    </div>
  </section>
</template>
