<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, ref, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useLoad } from '~/composables/useLoad'
import { useLoadMore } from '~/composables/useLoadMore'
import { useNow } from '~/composables/useNow'
import { api } from '~/lib/api'
import { runRowWords } from '~/lib/words/run'

/**
 * A project's runs (Decision 34), the newest first, a page at a time: each row is a run with where its diff came
 * from, its release, when it arrived and how many findings it kept, and leads to the run. The platform bounds a
 * page, and the button reads the next one.
 */
type Page = components['schemas']['RunPage']

const route = useRoute()
const project = computed(() => String(route.params.project))

const rows = shallowRef<Page['rows']>([])
const next = ref<string>()
const more = useLoadMore('more runs')
const now = useNow()

async function fetchRuns(cursor?: string): Promise<Page> {
  const { data } = await api.GET('/v1/projects/{project}/runs', { params: { path: { project: project.value }, query: { cursor } } })
  if (data === undefined) {
    throw new Error('the platform answered the runs with nothing')
  }
  return data
}

const load = useLoad('the runs', async () => {
  // A next page asked for before the list was read again is not this list's.
  more.reset()
  return fetchRuns()
})

// The list is drawn from the answer `useLoad` kept: one a newer reading replaced never reaches it.
watch(load.data, (page) => {
  if (page === undefined) {
    return
  }
  more.reset()
  rows.value = page.rows
  next.value = page.next
})

watch(project, () => {
  rows.value = []
  next.value = undefined
  void load.reload()
})

function readMore() {
  const cursor = next.value
  if (cursor === undefined) {
    return Promise.resolve()
  }
  return more.run(() => fetchRuns(cursor), (page) => {
    rows.value = [...rows.value, ...page.rows]
    next.value = page.next
  })
}
</script>

<template>
  <section class="mx-auto max-w-4xl py-4">
    <h1 class="sr-only">
      Runs
    </h1>
    <p v-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <template v-if="!load.pending.value && !load.error.value">
      <p v-if="rows.length === 0" role="status">
        No run yet. Upload one: run quorum with -f json, then drop the file on Upload.
      </p>
      <ul v-else aria-label="Runs" class="divide-y">
        <li v-for="row in rows" :key="row.number">
          <RouterLink :to="{ name: 'run', params: { project, run: row.number } }" class="inline-flex min-h-8 items-center underline-offset-4 hover:underline">
            <ShownText :text="runRowWords(row, now)" />
          </RouterLink>
        </li>
      </ul>
      <div v-if="next" class="mt-3">
        <Button variant="outline" :disabled="more.pending.value" @click="readMore">
          Show more runs
        </Button>
        <p v-if="more.words.value" role="status" class="mt-2 text-sm text-muted-foreground">
          <ShownText :text="more.words.value" />
        </p>
      </div>
    </template>
  </section>
</template>
