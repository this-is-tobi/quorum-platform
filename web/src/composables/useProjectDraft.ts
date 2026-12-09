import { ref, watch } from 'vue'
import { slugOf } from '~/lib/repository'

/**
 * The fields of a project being added, as 0.1.0's first-run form filled them and the add dialog does: the name and
 * the slug follow the repository (`<owner>-<name>` in lower case) until a person writes their own, and the default
 * branch starts at `main`. The platform checks every field again.
 */
export function useProjectDraft() {
  const repository = ref('')
  const name = ref('')
  const slug = ref('')
  const defaultBranch = ref('main')
  let nameEdited = false
  let slugEdited = false

  watch(repository, (address) => {
    const prefilled = slugOf(address)
    if (!nameEdited) {
      name.value = prefilled
    }
    if (!slugEdited) {
      slug.value = prefilled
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
    /** Empties the fields and lets the prefill follow the repository again. */
    clear() {
      repository.value = ''
      name.value = ''
      slug.value = ''
      defaultBranch.value = 'main'
      nameEdited = false
      slugEdited = false
    },
  }
}
