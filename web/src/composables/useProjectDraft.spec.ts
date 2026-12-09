import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { useProjectDraft } from './useProjectDraft'

describe('useProjectDraft', () => {
  it('starts on the branch main, with the other fields empty', () => {
    const draft = useProjectDraft()

    expect([draft.repository.value, draft.name.value, draft.slug.value, draft.defaultBranch.value]).toEqual(['', '', '', 'main'])
  })

  it('fills the name with the repository\'s name as written and the slug as <owner>-<name> in lower case', async () => {
    const draft = useProjectDraft()

    draft.repository.value = 'https://code.example.com/Acme/Payments'
    await nextTick()

    expect([draft.name.value, draft.slug.value]).toEqual(['Payments', 'acme-payments'])
  })

  it('leaves what a person wrote alone, each field on its own', async () => {
    const draft = useProjectDraft()
    draft.repository.value = 'https://code.example.com/acme/payments'
    await nextTick()

    draft.name.value = 'Payments'
    draft.editedName()
    draft.repository.value = 'https://code.example.com/acme/web'
    await nextTick()

    expect([draft.name.value, draft.slug.value]).toEqual(['Payments', 'acme-web'])
  })
})
