<script setup lang="ts">
import type { components } from '~/types/api'
import { computed, ref, watch } from 'vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { slugFrom } from '~/lib/repository'
import { rolesWith } from '~/lib/roles'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { changeTeamAction, newTeam, teamForm, teamNotSent } from '~/lib/words/teams'

/**
 * The dialog that makes a team, its name and a slug that follows the name until a person writes their own, or, given a team,
 * renames it: the slug is its address and never changes, so it is not asked. The platform's refusal of a slug that is taken
 * is shown under the slug, and any other under the fields. Each opening starts from the team as it is. What is done with the
 * team made or renamed is the page's to say (`saved`).
 */
const props = defineProps<{ team?: { slug: string, name: string } }>()
const emit = defineEmits<{ saved: [team: components['schemas']['TeamSummary']] }>()
const open = defineModel<boolean>('open', { default: false })

const session = useSession()
const name = ref('')
const slug = ref('')
const slugEdited = ref(false)
const busy = ref(false)
const refusal = ref<{ where: 'slug' | 'form', words: string }>()
const slugRefusal = computed(() => refusal.value?.where === 'slug' ? refusal.value.words : '')
const formRefusal = computed(() => refusal.value?.where === 'form' ? refusal.value.words : '')

watch(open, (now) => {
  if (now) {
    name.value = props.team?.name ?? ''
    slug.value = ''
    slugEdited.value = false
    refusal.value = undefined
  }
}, { immediate: true })
watch(name, (now) => {
  if (!slugEdited.value) {
    slug.value = slugFrom(now)
  }
})

async function send() {
  const { data } = props.team === undefined
    ? await api.POST('/v1/teams', { body: { name: name.value, slug: slug.value } })
    : await api.PATCH('/v1/teams/{team}', { params: { path: { team: props.team.slug } }, body: { name: name.value } })
  if (data === undefined) {
    throw new Error('the platform answered the team with nothing')
  }
  return data
}

async function save() {
  if (busy.value) {
    return
  }
  busy.value = true
  refusal.value = undefined
  try {
    const team = await send()
    open.value = false
    emit('saved', team)
  } catch (error) {
    const denied = { role: session.role(), action: changeTeamAction, can: rolesWith('members.write') }
    refusal.value = {
      where: error instanceof ApiProblem && error.code === 'team.slug-taken' ? 'slug' : 'form',
      words: error instanceof ApiProblem ? problemTitle(error, denied) : failureWords(teamNotSent, error),
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent :aria-describedby="undefined">
      <DialogHeader>
        <DialogTitle>
          <ShownText :text="team === undefined ? newTeam : teamForm.rename(team.name)" />
        </DialogTitle>
      </DialogHeader>
      <form class="grid gap-4" @submit.prevent="save">
        <Field>
          <FieldLabel for="team-name">
            {{ teamForm.name }}
          </FieldLabel>
          <Input id="team-name" v-model="name" required maxlength="100" autocomplete="off" />
        </Field>
        <Field v-if="team === undefined">
          <FieldLabel for="team-slug">
            {{ teamForm.slug }}
          </FieldLabel>
          <Input
            id="team-slug"
            v-model="slug"
            required
            maxlength="64"
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
            :aria-invalid="slugRefusal !== '' ? true : undefined"
            :aria-describedby="slugRefusal === '' ? 'team-slug-help' : 'team-slug-help team-slug-error'"
            @input="slugEdited = true"
          />
          <FieldDescription id="team-slug-help" class="text-xs/4">
            {{ teamForm.slugHelp }}
          </FieldDescription>
          <FieldError v-if="slugRefusal" id="team-slug-error">
            <ShownText :text="slugRefusal" />
          </FieldError>
        </Field>
        <p v-if="formRefusal" role="alert" class="text-destructive text-sm">
          <ShownText :text="formRefusal" />
        </p>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">
            {{ teamForm.cancel }}
          </Button>
          <Button type="submit" :busy="busy">
            {{ team === undefined ? teamForm.create : teamForm.save }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
