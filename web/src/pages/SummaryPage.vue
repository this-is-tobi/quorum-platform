<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { useLoad } from '~/composables/useLoad'
import { api } from '~/lib/api'
import { summaryWords } from '~/lib/words/summary'

/**
 * A project's summary (Decision 34): its last run, what is open, how it is triaged, how long the oldest open
 * finding has waited and how the kept findings moved. The platform counts it all from one reading of its
 * database; the page words what it was told.
 */
const route = useRoute()
const project = computed(() => String(route.params.project))

const load = useLoad('the summary', async () => {
  const { data } = await api.GET('/v1/projects/{project}', { params: { path: { project: project.value } } })
  if (data?.summary === undefined) {
    throw new Error('the platform answered the project with no summary')
  }
  return { name: data.name, summary: data.summary, at: new Date() }
})

watch(project, () => {
  load.data.value = undefined
  void load.reload()
})

const words = computed(() => {
  const loaded = load.data.value
  return loaded && !load.error.value ? summaryWords(loaded.name, loaded.summary, loaded.at) : undefined
})
</script>

<template>
  <section class="mx-auto max-w-4xl py-4">
    <h1 class="sr-only">
      Summary
    </h1>
    <p v-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <template v-if="words">
      <p class="text-lg font-semibold">
        <ShownText :text="words.head" />
      </p>
      <dl class="mt-3 grid grid-cols-[max-content_1fr] gap-x-6 gap-y-1">
        <template v-for="line in words.lines" :key="line.label">
          <dt class="text-muted-foreground">
            {{ line.label }}
          </dt>
          <dd>
            <ShownText :text="line.text" />
          </dd>
        </template>
      </dl>
    </template>
  </section>
</template>
