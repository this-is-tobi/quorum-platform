<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field } from '~/components/ui/field'
import { useLoad } from '~/composables/useLoad'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { ApiProblem } from '~/lib/api'
import { slugOf } from '~/lib/repository'
import { problemTitle } from '~/lib/words/problems'

/**
 * The first run (Decision 34): while the organization has no project, an admin is shown how
 * to add the first and how to upload a result to it, and anyone else who to ask. With a project,
 * there is nothing to start: the page leads on to the upload, the one view there is to go to
 * until the others arrive.
 */
const router = useRouter()
const { config, can } = useSession()
const projects = useProjects()
const load = useLoad('the projects', () => projects.load())

const isAdmin = computed(() => can('projects.write'))

const repository = ref('')
const name = ref('')
const slug = ref('')
const defaultBranch = ref('main')
const refusal = ref('')
const busy = ref(false)

// The name and the slug follow the repository until a person writes their own.
let nameEdited = false
let slugEdited = false
function editedName() { nameEdited = true }
function editedSlug() { slugEdited = true }
watch(repository, (address) => {
  const prefilled = slugOf(address)
  if (!nameEdited) {
    name.value = prefilled
  }
  if (!slugEdited) {
    slug.value = prefilled
  }
})

watch(() => projects.list.value?.length, (count) => {
  if (count) {
    void router.replace('/upload')
  }
}, { immediate: true })

const signIn = computed(() => config.value?.mode === 'local' ? 'a one-time code on this machine' : (config.value?.issuerHost ?? ''))

async function add() {
  busy.value = true
  refusal.value = ''
  try {
    await projects.add({ repository: repository.value, name: name.value, slug: slug.value, defaultBranch: defaultBranch.value })
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : `The platform did not answer: ${error instanceof Error ? error.message : String(error)}. Try again.`
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="mx-auto max-w-2xl py-8">
    <p v-if="load.words.value" role="status" class="text-sm text-muted">
      <ShownText :text="load.words.value" />
    </p>
    <template v-else-if="projects.list.value && projects.list.value.length === 0">
      <template v-if="isAdmin">
        <h1 class="text-2xl font-semibold">
          Welcome. No project yet.
        </h1>
        <p class="mt-4">
          1. Add a repository: https://&lt;host&gt;/&lt;owner&gt;/&lt;name&gt;
        </p>
        <form class="mt-3 flex max-w-md flex-col gap-3" @submit.prevent="add">
          <Field v-model="repository" label="Repository" type="url" placeholder="https://github.com/example/project" autocomplete="off" required />
          <Field v-model="name" label="Name" autocomplete="off" required @input="editedName" />
          <Field v-model="slug" label="Slug" autocomplete="off" spellcheck="false" required @input="editedSlug" />
          <Field v-model="defaultBranch" label="Default branch" autocomplete="off" spellcheck="false" required />
          <div>
            <Button type="submit" variant="primary" :disabled="busy">
              Add the project
            </Button>
          </div>
          <p v-if="refusal" role="alert" class="text-sm">
            <ShownText :text="refusal" />
          </p>
        </form>
        <p class="mt-6">
          2. Upload a first result: run quorum with -f json, then drop the file on Upload.
        </p>
        <p class="mt-6 text-sm text-muted">
          Reads results of quorum {{ config?.quorum.first }} to {{ config?.quorum.last }} · your sign-in: <ShownText :text="signIn" />
        </p>
      </template>
      <template v-else>
        <h1 class="text-2xl font-semibold">
          Welcome. No project yet: an admin adds the first repository.
        </h1>
      </template>
    </template>
  </section>
</template>
