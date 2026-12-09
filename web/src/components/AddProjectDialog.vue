<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useProjectDraft } from '~/composables/useProjectDraft'
import { useProjects } from '~/composables/useProjects'
import { useToast } from '~/composables/useToast'
import { ApiProblem } from '~/lib/api'
import { shownText } from '~/lib/shown-text'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { addedToast, addForm } from '~/lib/words/projects'

/**
 * The dialog that adds a project (the design's 5.2), for an admin: the repository, the name, the slug and the default
 * branch, prefilled from the repository as the first run's form is. The platform's refusal of a slug that is taken
 * or of a repository it does not accept is shown under its field, and any other under the fields. On success the
 * dialog waits for the shell's list to hold the new project, closes, says `Added <project>.` and goes to the project's
 * dashboard, which therefore never has to look for it.
 */
const emit = defineEmits<{ added: [project: { slug: string, name: string }] }>()
const open = defineModel<boolean>('open', { default: false })

const router = useRouter()
const projects = useProjects()
const { say } = useToast()
const draft = useProjectDraft()
const { repository, name, slug, defaultBranch } = draft
const ids = { repository: 'add-repository', name: 'add-name', slug: 'add-slug', branch: 'add-branch' }

type Where = 'repository' | 'slug' | 'form'
const refusal = ref<{ where: Where, title: string } | undefined>()
const busy = ref(false)
const shownAt = (where: Where) => computed(() => refusal.value?.where === where ? refusal.value.title : '')
const repositoryRefusal = shownAt('repository')
const slugRefusal = shownAt('slug')
const formRefusal = shownAt('form')

// The fields of an earlier opening are not the next one's.
watch(open, (now) => {
  if (now) {
    draft.clear()
    refusal.value = undefined
  }
})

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
    open.value = false
    say(shownText(addedToast(project.name)))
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
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :show-close-button="false" :aria-describedby="undefined">
      <form class="grid gap-4" @submit.prevent="add">
        <DialogHeader>
          <DialogTitle>{{ addForm.title }}</DialogTitle>
        </DialogHeader>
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
          <FieldDescription :id="`${ids.repository}-help`">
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
          <Input :id="ids.name" v-model="name" required autocomplete="off" @input="draft.editedName()" />
        </Field>
        <Field>
          <FieldLabel :for="ids.slug">
            {{ addForm.slug }}
          </FieldLabel>
          <Input
            :id="ids.slug"
            v-model="slug"
            required
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
            :aria-invalid="slugRefusal !== '' ? true : undefined"
            :aria-describedby="describedBy(ids.slug, slugRefusal)"
            @input="draft.editedSlug()"
          />
          <FieldDescription :id="`${ids.slug}-help`">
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
        <p v-if="formRefusal" role="alert" class="text-destructive text-sm">
          <ShownText :text="formRefusal" />
        </p>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ addForm.cancel }}
          </Button>
          <Button type="submit" :disabled="busy">
            {{ addForm.submit }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
