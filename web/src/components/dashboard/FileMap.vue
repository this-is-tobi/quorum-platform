<script setup lang="ts">
import type { components } from '~/types/api'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { useLoad } from '~/composables/useLoad'
import { useRefreshWhenStale } from '~/composables/useRefreshWhenStale'
import { api } from '~/lib/api'
import { fileMap } from '~/lib/file-map'
import { shownText } from '~/lib/shown-text'
import { findingWords, folderWords, linePill, mapNote, mapWhat } from '~/lib/words/dashboard'
import { judgementNames } from '~/lib/words/graphs'
import { noFigures } from '~/lib/words/problems'

/**
 * A project's findings by folder and file, each a link that wears its judgement: the ones that have a seat in the
 * half circle and no other, read page after page until there is none.
 */
const props = defineProps<{ project: string }>()

// Open and of any judgement; what the list leaves out unless asked, the suppressed and the discarded, has no seat.
const seated = 'status:open judgement:all'

// Past this many files a folder may break across columns: kept whole, it would leave the others empty.
const shortFolder = 8

let readAt: number | undefined

async function read() {
  const rows: components['schemas']['FindingRow'][] = []
  let cursor: string | undefined
  do {
    const { data } = await api.GET('/v1/projects/{project}/findings', { params: { path: { project: props.project }, query: { q: seated, sort: 'file', limit: 200, cursor } } })
    if (data === undefined) {
      throw new Error(noFigures)
    }
    rows.push(...data.rows)
    cursor = data.next
  } while (cursor !== undefined)
  readAt = Date.now()
  return rows
}

const load = useLoad(mapWhat, read)
useRefreshWhenStale(() => readAt, () => void load.reload(), () => load.pending.value)

const folders = computed(() => load.data.value && fileMap(load.data.value))
</script>

<template>
  <ProblemNotice v-if="load.error.value !== undefined" :message="load.words.value" @reload="load.reload()" />
  <template v-else-if="folders">
    <div data-map class="qp-sheet gap-x-14 px-4 py-6 [column-rule:1px_solid_var(--border)] [columns:3_17.5rem] sm:px-7">
      <section v-for="folder in folders" :key="folder.path" class="mb-4.5 last:mb-0" :class="folder.files.length <= shortFolder && 'break-inside-avoid'">
        <h3 class="mb-0.5 break-after-avoid font-mono text-[0.84375rem] text-muted-foreground wrap-anywhere">
          <ShownText :text="folderWords(folder.path)" />
        </h3>
        <ul>
          <li v-for="file in folder.files" :key="file.path" class="flex break-inside-avoid flex-wrap items-center gap-x-1.5 gap-y-1 py-1">
            <span data-file class="mr-auto min-w-0 font-semibold wrap-anywhere"><ShownText :text="file.name" /></span>
            <RouterLink
              v-for="finding in file.findings"
              :key="finding.number"
              :to="{ name: 'finding', params: { project, finding: finding.number } }"
              class="qp-pill"
              :class="`qp-pill-${finding.judgement.value}`"
              :title="judgementNames[finding.judgement.value]"
              :aria-label="findingWords(finding.number, shownText(file.name), finding.line, judgementNames[finding.judgement.value])"
            >
              {{ linePill(finding.line, finding.number) }}
            </RouterLink>
          </li>
        </ul>
      </section>
    </div>
    <p class="mt-2.5 text-sm text-muted-foreground">
      {{ mapNote }}
    </p>
  </template>
  <p v-else role="status" data-loading class="min-h-6 text-muted-foreground">
    {{ load.words.value }}
  </p>
</template>
