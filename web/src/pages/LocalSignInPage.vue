<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import CodeField from '~/components/CodeField.vue'
import DoorSeats from '~/components/DoorSeats.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { Button, buttonVariants } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { asksToConfirm } from '~/composables/useStepUp'
import { api, ApiProblem } from '~/lib/api'
import { cn } from '~/lib/cn'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { returnPath, signInNotice } from '~/lib/words/sign-in'
import { stepUpWords } from '~/lib/words/step-up'

/**
 * The sign-in page of the single-machine mode (Decision 34): the code the platform printed
 * on its console signs the one local admin in, and another can be printed once a minute. The admin signed in already is asked
 * for one to confirm it is them, and has a way back to where they were.
 */
const route = useRoute()
const router = useRouter()
const session = useSession()

const back = computed(() => returnPath(route.query.return))
const confirms = computed(() => session.me.value !== null && asksToConfirm(route.query))

const code = ref('')
const busy = ref(false)
// What the address says of the session that ended, said over the form for as long as the page is open: it stays true,
// and a sheet taken away would move the form from under the pointer.
const ended = signInNotice({ ended: route.query.ended })
const message = ref('')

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
    await router.push(back.value)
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
  <section class="flex flex-col items-center">
    <DoorSeats />
    <h1 class="qp-title mt-13 wrap-anywhere">
      {{ confirms ? stepUpWords.title : 'Sign in on this machine' }}
    </h1>
    <p class="mt-3 max-w-[34em] text-base text-muted-foreground">
      Enter the code the platform printed on its console.
    </p>
    <ProblemNotice v-if="ended" class="mt-6.5 max-w-[34em]" :message="ended" calm :reloadable="false" />
    <form class="mt-6.5 flex w-full flex-col items-center gap-6.5" @submit.prevent="signIn">
      <CodeField id="code" v-model="code" label="One-time code" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" required />
      <div class="flex max-w-full flex-wrap items-center justify-center gap-2.5">
        <Button type="submit" size="xl" :busy="busy">
          Sign in
        </Button>
        <Button type="button" variant="outline" class="h-auto min-h-11 py-2 whitespace-normal" @click="printNewCode">
          Print a new code
        </Button>
        <RouterLink v-if="confirms" :to="back" class="hover:no-underline" :class="cn(buttonVariants({ variant: 'outline' }), 'h-auto min-h-11 py-2 whitespace-normal')">
          {{ stepUpWords.goBack }}
        </RouterLink>
      </div>
    </form>
    <!-- The region is there before its words, so that a screen reader announces them; it holds no room until it has some. -->
    <p role="status" class="max-w-[34em] text-[0.9375rem]" :class="message && 'mt-4'">
      <ShownText v-if="message" :text="message" />
    </p>
  </section>
</template>
