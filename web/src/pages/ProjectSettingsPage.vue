<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ArchiveDialog from '~/components/ArchiveDialog.vue'
import CiTrustCard from '~/components/CiTrustCard.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ProjectsFailed from '~/components/ProjectsFailed.vue'
import RulesCard from '~/components/RulesCard.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '~/components/ui/card'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { Skeleton } from '~/components/ui/skeleton'
import { useAddressProject } from '~/composables/useAddressProject'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { lookingForProject, projectUnchecked, unknownProject } from '~/lib/words/dashboard'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { settingsWords } from '~/lib/words/projects'
import { goToOverview } from '~/lib/words/shell'

/**
 * A project's settings (the design's 5.2): its details, which an admin edits and saves (the name, the repository and
 * the default branch; the slug is the project's address and in CI's trust, and never changes), the same values
 * read-only for anyone else and for an archived project, which the platform refuses to change, then the card of the
 * project's CI trust (`CiTrustCard`), drawn for every role, since it tells the ones that may not manage it which role
 * can, then the card of the project's rule (`RulesCard`), which resolves a finding that complete runs no longer see and is drawn for
 * every role as well, and, for an active project, for an admin of the organization, the card that archives it after the alert dialog's question. A refusal
 * of the platform is shown as its title: under the repository for a repository it does not accept, else under the
 * fields. A project the list does not hold is said, never another in its place.
 */
type Project = components['schemas']['Project']

const route = useRoute()
const projects = useProjects()
const { can } = useSession()

const slug = computed(() => String(route.params.project))
// A project the list does not hold yet is waited for before it is said unknown, as the dashboard does.
const address = useAddressProject(slug)
const project = address.project
const failed = computed(() => projects.failure.value !== null)

const active = computed(() => project.value !== undefined && project.value.archivedAt === undefined && !failed.value)
const editable = computed(() => active.value && can('projects.write', slug.value))
// An admin of this project alone edits it and does not archive it: that is the organization's.
const archivable = computed(() => active.value && can('projects.manage'))

// The fields are the person's while they edit: the list read again behind them never replaces what is typed.
const draft = reactive({ name: '', repository: '', defaultBranch: '' })
let filling = false
function fill(from: Project | undefined) {
  filling = true
  draft.name = from?.name ?? ''
  draft.repository = from?.repository ?? ''
  draft.defaultBranch = from?.defaultBranch ?? ''
  filling = false
}
const busy = ref(false)
const saved = ref(false)
const refusal = ref<{ where: 'repository' | 'form', title: string } | undefined>()
// The page is reused when the person switches project: what was said of one project is not said of the next.
watch(slug, () => {
  fill(project.value)
  saved.value = false
  refusal.value = undefined
}, { immediate: true })
watch(() => project.value === undefined, (missing, wasMissing) => {
  if (wasMissing && !missing) {
    fill(project.value)
  }
})

const changes = computed(() => {
  const held = project.value
  return {
    ...(held !== undefined && draft.name !== held.name ? { name: draft.name } : {}),
    ...(held !== undefined && draft.repository !== held.repository ? { repository: draft.repository } : {}),
    ...(held !== undefined && draft.defaultBranch !== held.defaultBranch ? { defaultBranch: draft.defaultBranch } : {}),
  }
})
const dirty = computed(() => Object.keys(changes.value).length > 0)

const repositoryRefusal = computed(() => refusal.value?.where === 'repository' ? refusal.value.title : '')
const formRefusal = computed(() => refusal.value?.where === 'form' ? refusal.value.title : '')

// A person's edit takes `Saved.` away; the platform's own answer, filled in after a save, does not.
watch(draft, () => {
  if (!filling) {
    saved.value = false
  }
}, { flush: 'sync' })

async function save() {
  // A press with nothing to save does nothing: the button says so with `aria-disabled`, which keeps the focus.
  if (!dirty.value) {
    return
  }
  // The answer is for the project that was asked: one that arrives after the person switched is dropped.
  const asked = slug.value
  busy.value = true
  saved.value = false
  refusal.value = undefined
  try {
    const changed = await projects.update(asked, changes.value)
    if (slug.value === asked) {
      fill(changed)
      saved.value = true
    }
  } catch (error) {
    if (slug.value !== asked) {
      return
    }
    refusal.value = error instanceof ApiProblem
      ? { where: error.code === 'project.repository-invalid' ? 'repository' : 'form', title: problemTitle(error) }
      : { where: 'form', title: failureWords('The platform did not answer', error) }
  } finally {
    busy.value = false
  }
}

const asking = ref(false)
const archiveButtonId = 'settings-archive'

// The dialog is the page's for as long as the page shows the project, so that archiving never unmounts it half way
// through its own answer. Once it closes the focus goes to the button that asked, or, when archiving took that away,
// to the page's content, whose first element is now the archived banner with its `Restore`.
function focusAfterQuestion(event: Event) {
  event.preventDefault()
  ;(document.getElementById(archiveButtonId) ?? document.getElementById('main'))?.focus()
}

// What anyone who may not edit reads: the same four values, as the text they are.
const readOnlyRows = computed(() => project.value === undefined
  ? []
  : [
      { label: settingsWords.name, value: project.value.name, mono: false },
      { label: settingsWords.repository, value: project.value.repository, mono: true },
      { label: settingsWords.defaultBranch, value: project.value.defaultBranch, mono: true },
      { label: settingsWords.slug, value: project.value.slug, mono: true },
    ])
</script>

<template>
  <section class="flex flex-col gap-6">
    <ProjectsFailed v-if="failed" :title="projects.failure.value ?? ''" />

    <section v-else-if="address.state.value === 'unknown'" class="flex flex-col items-start gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="unknownProject(slug)" />
      </h1>
      <Button as-child variant="outline" size="sm">
        <RouterLink :to="{ name: 'overview' }">
          {{ goToOverview }}
        </RouterLink>
      </Button>
    </section>

    <section v-else-if="address.state.value === 'unread'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <ProblemNotice :message="projectUnchecked(slug)" @reload="address.check()" />
    </section>

    <section v-else-if="address.state.value === 'looking'" class="flex flex-col gap-3">
      <h1 class="text-xl font-semibold tracking-tight wrap-anywhere">
        <ShownText :text="slug" />
      </h1>
      <!-- The region is there for the whole wait and its words come at 300 ms, so that a screen reader announces them. -->
      <p role="status" class="min-h-5 text-sm text-muted-foreground">
        <ShownText v-if="address.slow.value" :text="lookingForProject(slug)" />
      </p>
      <Skeleton v-if="address.slow.value" class="h-24 w-full max-w-3xl" />
    </section>

    <Skeleton v-else-if="address.state.value === 'loading' && address.slow.value" class="h-40 w-full max-w-3xl" />

    <template v-else-if="project !== undefined">
      <h1 class="text-xl font-semibold tracking-tight">
        {{ settingsWords.title }}
      </h1>

      <Card role="region" :aria-label="settingsWords.details" class="max-w-3xl">
        <CardHeader>
          <CardTitle>
            <h2>{{ settingsWords.details }}</h2>
          </CardTitle>
        </CardHeader>
        <CardContent>
          <template v-if="!editable">
            <dl class="grid gap-4 text-sm">
              <div v-for="row in readOnlyRows" :key="row.label" class="grid gap-1">
                <dt class="font-medium">
                  {{ row.label }}
                </dt>
                <dd class="wrap-anywhere" :class="row.mono && 'font-mono'">
                  <ShownText :text="row.value" />
                </dd>
              </div>
            </dl>
            <p class="text-muted-foreground mt-4 text-sm">
              {{ settingsWords.slugNote }}
            </p>
          </template>
          <form v-else class="grid gap-4" @submit.prevent="save">
            <Field>
              <FieldLabel for="settings-name">
                {{ settingsWords.name }}
              </FieldLabel>
              <Input id="settings-name" v-model="draft.name" required autocomplete="off" />
            </Field>
            <Field>
              <FieldLabel for="settings-repository">
                {{ settingsWords.repository }}
              </FieldLabel>
              <Input
                id="settings-repository"
                v-model="draft.repository"
                type="url"
                required
                autocomplete="off"
                spellcheck="false"
                class="font-mono"
                :aria-invalid="repositoryRefusal !== '' ? true : undefined"
                :aria-describedby="repositoryRefusal !== '' ? 'settings-repository-error' : undefined"
              />
              <FieldError v-if="repositoryRefusal" id="settings-repository-error">
                <ShownText :text="repositoryRefusal" />
              </FieldError>
            </Field>
            <Field>
              <FieldLabel for="settings-branch">
                {{ settingsWords.defaultBranch }}
              </FieldLabel>
              <Input id="settings-branch" v-model="draft.defaultBranch" required autocomplete="off" spellcheck="false" class="font-mono" />
            </Field>
            <Field>
              <dl>
                <dt class="text-sm/none font-medium">
                  {{ settingsWords.slug }}
                </dt>
                <dd class="mt-3 font-mono text-sm wrap-anywhere" aria-describedby="settings-slug-note">
                  <ShownText :text="project.slug" />
                </dd>
              </dl>
              <FieldDescription id="settings-slug-note">
                {{ settingsWords.slugNote }}
              </FieldDescription>
            </Field>
            <p v-if="formRefusal" role="alert" class="text-destructive text-sm">
              <ShownText :text="formRefusal" />
            </p>
            <div class="flex flex-wrap items-center gap-3">
              <Button type="submit" :busy="busy" :aria-disabled="dirty ? undefined : 'true'">
                {{ settingsWords.save }}
              </Button>
              <p role="status" class="text-muted-foreground text-sm">
                {{ saved ? settingsWords.saved : '' }}
              </p>
            </div>
          </form>
        </CardContent>
      </Card>

      <!-- Keyed by the project, so that one project's bindings are never drawn under another's. -->
      <CiTrustCard :key="project.slug" :project="project" />

      <!-- Keyed too, and before the archive card: what a rule resolves is changed by the same person who archives. -->
      <RulesCard :key="project.slug" :project="project" class="max-w-3xl" />

      <Card v-if="archivable" role="region" :aria-label="settingsWords.archive" class="max-w-3xl">
        <CardHeader>
          <CardTitle>
            <h2>{{ settingsWords.archive }}</h2>
          </CardTitle>
          <CardDescription>{{ settingsWords.archiveNote }}</CardDescription>
        </CardHeader>
        <CardContent>
          <Button :id="archiveButtonId" type="button" variant="outline" @click="asking = true">
            {{ settingsWords.archiveButton }}
          </Button>
        </CardContent>
      </Card>
      <ArchiveDialog v-model:open="asking" :project="project" @close-auto-focus="focusAfterQuestion" />
    </template>
  </section>
</template>
