<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { Field, FieldLabel } from '~/components/ui/field'
import { Input } from '~/components/ui/input'
import { useSession } from '~/composables/useSession'
import { api, ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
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

function words(error: unknown): string {
  if (error instanceof ApiProblem) {
    return problemTitle(error)
  }
  return failureWords('The platform did not answer', error)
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
  <section>
    <h1 class="text-xl font-semibold tracking-tight">
      Sign in on this machine
    </h1>
    <p class="mt-1 text-sm text-muted-foreground">
      Enter the code the platform printed on its console.
    </p>
    <form class="mt-6 flex flex-col gap-4" @submit.prevent="signIn">
      <Field>
        <FieldLabel for="code">
          One-time code
        </FieldLabel>
        <Input id="code" v-model="code" class="font-mono" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" required />
      </Field>
      <div class="flex flex-wrap gap-2">
        <Button type="submit" :disabled="busy">
          Sign in
        </Button>
        <Button type="button" variant="secondary" @click="printNewCode">
          Print a new code
        </Button>
      </div>
    </form>
    <!-- The region is there before its words, so that a screen reader announces them; it holds no room until it has some. -->
    <p role="status" class="text-sm" :class="message && 'mt-4'">
      <ShownText v-if="message" :text="message" />
    </p>
  </section>
</template>
