<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useProjectDraft } from '~/composables/useProjectDraft'
import { useProjects } from '~/composables/useProjects'
import { ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { addForm } from '~/lib/words/projects'

/**
 * The form that adds a project (the design's 5.2 and 5.11), which the add dialog and the first run both draw: the
 * repository, the name, the slug and the default branch, the name and the slug prefilled from the repository. The
 * platform's refusal of a slug that is taken or of a repository it does not accept is shown under its field, and any
 * other under the fields. On success it waits for the shell's list to hold the new project, says `added`, and goes
 * to the project's dashboard, which therefore never has to look for it. `busy` is true from the submit to the end of that
 * move, so that the page that draws the form can keep drawing it until it is gone. `prefix` keeps the ids of two forms apart; the
 * `actions` slot holds what comes before the submit button (the dialog's `Cancel`).
 */
const props = withDefaults(defineProps<{ prefix?: string, columns?: boolean }>(), { prefix: 'add', columns: false })
const emit = defineEmits<{ added: [project: components['schemas']['Project']] }>()
// True from the submit to the end of the move to the new dashboard, so that what draws the form can stay as it is until then.
const busy = defineModel<boolean>('busy', { default: false })

const router = useRouter()
const projects = useProjects()
const draft = useProjectDraft()
const { repository, name, slug, defaultBranch } = draft
const ids = computed(() => ({ repository: `${props.prefix}-repository`, name: `${props.prefix}-name`, slug: `${props.prefix}-slug`, branch: `${props.prefix}-branch` }))

type Where = 'repository' | 'slug' | 'form'
const refusal = ref<{ where: Where, title: string } | undefined>()
const shownAt = (where: Where) => computed(() => refusal.value?.where === where ? refusal.value.title : '')
const repositoryRefusal = shownAt('repository')
const slugRefusal = shownAt('slug')
const formRefusal = shownAt('form')

function refused(error: unknown): { where: Where, title: string } {
  if (error instanceof ApiProblem) {
    const where = error.code === 'project.slug-taken' ? 'slug' : error.code === 'project.repository-invalid' ? 'repository' : 'form'
    return { where, title: problemTitle(error) }
  }
  return { where: 'form', title: failureWords('The platform did not answer', error) }
}

async function add() {
  busy.value = true
  refusal.value = undefined
  try {
    const project = await projects.add({ repository: repository.value, name: name.value, slug: slug.value, defaultBranch: defaultBranch.value })
    emit('added', project)
    await router.push({ name: 'dashboard', params: { project: project.slug } })
  } catch (error) {
    refusal.value = refused(error)
  } finally {
    busy.value = false
  }
}

// A field's help, and its error while it has one, which a screen reader reads after the field's name.
const describedBy = (id: string, error: string) => error === '' ? `${id}-help` : `${id}-help ${id}-error`
const spanning = computed(() => props.columns ? 'sm:col-span-2' : undefined)
</script>

<template>
  <form class="grid gap-4" :class="columns ? 'sm:grid-cols-2' : undefined" @submit.prevent="add">
    <Field>
      <FieldLabel :for="ids.repository">
        {{ addForm.repository }}
      </FieldLabel>
      <Input
        :id="ids.repository"
        v-model="repository"
        type="url"
        :placeholder="addForm.repositoryExample"
        required
        autocomplete="off"
        spellcheck="false"
        class="font-mono"
        :aria-invalid="repositoryRefusal !== '' ? true : undefined"
        :aria-describedby="describedBy(ids.repository, repositoryRefusal)"
      />
      <FieldDescription :id="`${ids.repository}-help`" class="text-xs/4">
        {{ addForm.repositoryHelp }}
      </FieldDescription>
      <FieldError v-if="repositoryRefusal" :id="`${ids.repository}-error`">
        <ShownText :text="repositoryRefusal" />
      </FieldError>
    </Field>
    <Field>
      <FieldLabel :for="ids.name">
        {{ addForm.name }}
      </FieldLabel>
      <Input :id="ids.name" v-model="name" :placeholder="addForm.nameExample" required autocomplete="off" @input="draft.editedName()" />
    </Field>
    <Field>
      <FieldLabel :for="ids.slug">
        {{ addForm.slug }}
      </FieldLabel>
      <Input
        :id="ids.slug"
        v-model="slug"
        :placeholder="addForm.slugExample"
        required
        autocomplete="off"
        spellcheck="false"
        class="font-mono"
        :aria-invalid="slugRefusal !== '' ? true : undefined"
        :aria-describedby="describedBy(ids.slug, slugRefusal)"
        @input="draft.editedSlug()"
      />
      <FieldDescription :id="`${ids.slug}-help`" class="text-xs/4">
        {{ addForm.slugHelp }}
      </FieldDescription>
      <FieldError v-if="slugRefusal" :id="`${ids.slug}-error`">
        <ShownText :text="slugRefusal" />
      </FieldError>
    </Field>
    <Field>
      <FieldLabel :for="ids.branch">
        {{ addForm.defaultBranch }}
      </FieldLabel>
      <Input :id="ids.branch" v-model="defaultBranch" required autocomplete="off" spellcheck="false" class="font-mono" />
    </Field>
    <p v-if="formRefusal" role="alert" class="text-destructive text-sm" :class="spanning">
      <ShownText :text="formRefusal" />
    </p>
    <div class="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end" :class="spanning">
      <slot name="actions" />
      <Button type="submit" :disabled="busy">
        {{ addForm.submit }}
      </Button>
    </div>
  </form>
</template>
