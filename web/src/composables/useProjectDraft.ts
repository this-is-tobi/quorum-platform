import { ref, watch } from 'vue'
import { nameOf, slugOf } from '~/lib/repository'

/**
 * The fields of a project being added, which the add form fills: the name and the slug follow the repository (the
 * name is its `<name>` as written, the slug `<owner>-<name>` in lower case) until a person writes their own, and the
 * default branch starts at `main`. The platform checks every field again.
 */
export function useProjectDraft() {
  const repository = ref('')
  const name = ref('')
  const slug = ref('')
  const defaultBranch = ref('main')
  let nameEdited = false
  let slugEdited = false

  watch(repository, (address) => {
    if (!nameEdited) {
      name.value = nameOf(address)
    }
    if (!slugEdited) {
      slug.value = slugOf(address)
    }
  })

  return {
    repository,
    name,
    slug,
    defaultBranch,
    /** Keeps the name a person wrote from being replaced by the prefill. */
    editedName() {
      nameEdited = true
    },
    /** Keeps the slug a person wrote from being replaced by the prefill. */
    editedSlug() {
      slugEdited = true
    },
  }
}
