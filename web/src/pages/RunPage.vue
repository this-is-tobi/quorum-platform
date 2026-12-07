<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { runWords } from '~/lib/words/run'

/**
 * A run (Decision 34): who sent it and how, when it ran, each profile with its stages, then what adapted, the
 * lanes, the tokens, the calls, the gaps, what was left out, the flags and the related code, in the result's own
 * numbers. A run stored and not read says so, and offers the result to download; a run refused when it was read
 * says why, in the title of the problem the read met.
 */
const route = useRoute()
const { config } = useSession()

const project = computed(() => String(route.params.project))
const number = computed(() => Number(route.params.run))

const load = useLoad('the run', async () => {
  const { data } = await api.GET('/v1/projects/{project}/runs/{run}', { params: { path: { project: project.value, run: number.value } } })
  if (data === undefined) {
    throw new Error('the platform answered the run with nothing')
  }
  return data
})

watch([project, number], () => {
  load.data.value = undefined
  void load.reload()
})

const words = computed(() => {
  const run = load.data.value
  return run && !load.error.value ? runWords(run, { project: project.value, quorum: config.value?.quorum ?? { first: '', last: '' } }) : undefined
})
const download = computed(() => `/v1/projects/${encodeURIComponent(project.value)}/runs/${number.value}/result`)
</script>

<template>
  <section class="mx-auto max-w-4xl py-4">
    <p v-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>

    <template v-if="words">
      <h1 class="text-lg font-semibold">
        <ShownText :text="words.head" />
      </h1>
      <p v-if="words.facts" class="mt-1 text-muted-foreground">
        <ShownText :text="words.facts" />
      </p>
      <p v-if="words.download" class="mt-3">
        <a :href="download" download class="underline underline-offset-4">Download the result</a>
      </p>

      <ul v-if="words.profiles.length > 0" aria-label="Profiles" class="mt-4 space-y-3">
        <li v-for="(profile, index) in words.profiles" :key="index">
          <p class="whitespace-pre-wrap">
            <ShownText :text="profile.line" />
          </p>
          <p v-if="profile.stages" class="pl-4 text-muted-foreground">
            <ShownText :text="profile.stages" />
          </p>
          <p v-if="profile.recovered" class="pl-4 text-muted-foreground">
            <ShownText :text="profile.recovered" />
          </p>
        </li>
      </ul>

      <dl v-if="words.details.length > 0" class="mt-4 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1">
        <template v-for="line in words.details" :key="line.label">
          <dt class="text-muted-foreground">
            {{ line.label }}
          </dt>
          <dd>
            <ul>
              <li v-for="(item, index) in line.items" :key="index">
                <ShownText :text="item" />
              </li>
            </ul>
          </dd>
        </template>
      </dl>
    </template>
  </section>
</template>
