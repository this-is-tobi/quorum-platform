<script setup lang="ts">
import { computed } from 'vue'
import FactList from '~/components/FactList.vue'
import PageHead from '~/components/PageHead.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import TriageSettingsCard from '~/components/TriageSettingsCard.vue'
import { useLoad } from '~/composables/useLoad'
import { useSession } from '~/composables/useSession'
import { api } from '~/lib/api'
import { rolesWith } from '~/lib/roles'
import { choiceParts, platformAction, platformLead, platformTitle, platformWhat } from '~/lib/words/platform'

/**
 * What the platform chose (the design's 5.9): Decision 31's lines, which the API sends as the start log prints them, each a name,
 * a colon and what it says, drawn word for word as lists of facts under the headings of `choiceGroups`; a line of a name it
 * does not know is under `Other`. The page reads its own call and fails and loads alone. The days a decision holds
 * (`TriageSettingsCard`), which an admin sets, are drawn last. They read a call of their own, so they are drawn under the
 * failure when the choices did not load, for the role the page is for: a role that cannot open the page is told so and is
 * shown neither.
 */
const session = useSession()

const denied = { role: session.me.value?.role ?? '', action: platformAction, can: rolesWith('settings.read') }
const load = useLoad(platformWhat, async () => {
  const { data } = await api.GET('/v1/admin/choices')
  if (data === undefined) {
    throw new Error('the platform answered its choices with nothing')
  }
  return data
}, denied)

const parts = computed(() => choiceParts(load.data.value?.lines ?? []))
const days = computed(() => load.error.value ? session.can('settings.read') : !load.words.value && load.data.value !== undefined)
</script>

<template>
  <section class="flex flex-col gap-6">
    <PageHead :title="platformTitle">
      <template #lead>
        <p>{{ platformLead }}</p>
      </template>
    </PageHead>

    <ProblemNotice v-if="load.error.value" :message="load.words.value" @reload="load.reload()" />
    <p v-else-if="load.words.value" role="status" class="text-sm text-muted-foreground">
      <ShownText :text="load.words.value" />
    </p>
    <div v-else-if="load.data.value" class="flex flex-col gap-6.5">
      <FactList v-for="part in parts" :key="part.title" :title="part.title" :facts="part.facts" />
    </div>

    <TriageSettingsCard v-if="days" class="mt-4" />
  </section>
</template>
