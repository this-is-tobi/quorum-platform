<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field } from '~/components/ui/field'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { problemTitle } from '~/lib/words/problems'
import { returnPath, signInNotice } from '~/lib/words/sign-in'

/**
 * The sign-in page of the single-machine mode (Decision 34): the code the platform printed
 * on its console signs the one local admin in, and another can be printed once a minute.
 */
const route = useRoute()
const router = useRouter()
const session = useSession()

const code = ref('')
const busy = ref(false)
const message = ref(signInNotice({ ended: route.query.ended }) ?? '')
const notice = computed(() => message.value)

function words(error: unknown): string {
  if (error instanceof ApiProblem) {
    return problemTitle(error)
  }
  return `The platform did not answer: ${error instanceof Error ? error.message : String(error)}. Try again.`
}

async function signIn() {
  busy.value = true
  try {
    await api.POST('/auth/local', { body: { code: code.value } })
    await session.reload()
    await router.push(returnPath(route.query.return))
  } catch (error) {
    message.value = words(error)
  } finally {
    busy.value = false
  }
}

async function printNewCode() {
  try {
    await api.POST('/auth/local/code')
    message.value = 'A new code is on the console.'
  } catch (error) {
    message.value = words(error)
  }
}
</script>

<template>
  <section class="mx-auto max-w-2xl py-8">
    <h1 class="text-2xl font-semibold">
      Sign in on this machine
    </h1>
    <p class="mt-2 text-muted">
      Enter the code the platform printed on its console.
    </p>
    <form class="mt-6 flex max-w-xs flex-col gap-3" @submit.prevent="signIn">
      <Field v-model="code" label="One-time code" autocomplete="off" autocapitalize="characters" spellcheck="false" required />
      <div class="flex gap-2">
        <Button type="submit" variant="primary" :disabled="busy">
          Sign in
        </Button>
        <Button @click="printNewCode">
          Print a new code
        </Button>
      </div>
    </form>
    <p v-if="notice" role="status" class="mt-4 text-sm">
      <ShownText :text="notice" />
    </p>
  </section>
</template>
