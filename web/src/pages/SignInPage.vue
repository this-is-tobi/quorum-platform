<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import DoorSeats from '~/components/DoorSeats.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import ShownText from '~/components/ShownText.vue'
import { buttonVariants } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { asksToConfirm } from '~/composables/useStepUp'
import { cn } from '~/lib/cn'
import { firstRunWords } from '~/lib/words/first-run'
import { returnPath, signInNotice } from '~/lib/words/sign-in'
import { confirmHref, stepUpWords } from '~/lib/words/step-up'

/**
 * The sign-in page of the OIDC mode (Decision 34): the one button that begins the
 * sign-in at the identity provider, and, when the address says one went wrong, what, in a sheet above the button: a failure has
 * the mark of a refusal, a session that ended does not. A person who is signed in is here because they were asked to confirm it is them
 * and were not taken at it: the page says why, and leads to another try and back to where they were.
 */
const route = useRoute()
const { config, me } = useSession()

const notice = computed(() => signInNotice(route.query))
const ended = computed(() => route.query.ended !== undefined)
const back = computed(() => returnPath(route.query.return))
const login = computed(() => `/auth/login?return=${encodeURIComponent(back.value)}`)
const confirms = computed(() => me.value !== null && asksToConfirm(route.query))
</script>

<template>
  <section class="flex flex-col items-center">
    <DoorSeats />
    <h1 class="qp-title mt-13 wrap-anywhere">
      {{ confirms ? stepUpWords.title : 'Sign in to quorum-platform' }}
    </h1>
    <p class="mt-3 max-w-[34em] text-base text-muted-foreground">
      {{ confirms ? stepUpWords.why : firstRunWords.line }}
    </p>
    <ProblemNotice v-if="notice" class="mt-6.5 max-w-[34em]" :message="notice" :calm="ended" :reloadable="false" />
    <div v-if="confirms" class="mt-6.5 flex max-w-full flex-wrap justify-center gap-3">
      <a :href="confirmHref(back)" class="max-w-full hover:no-underline" :class="cn(buttonVariants({ size: 'xl' }))">{{ stepUpWords.provider.go }}</a>
      <RouterLink :to="back" class="max-w-full hover:no-underline" :class="cn(buttonVariants({ variant: 'outline', size: 'xl' }))">
        {{ stepUpWords.goBack }}
      </RouterLink>
    </div>
    <a v-else :href="login" class="mt-6.5 max-w-full wrap-anywhere hover:no-underline" :class="cn(buttonVariants({ size: 'xl' }))">
      <span>Sign in with <ShownText :text="config?.issuerHost ?? ''" /></span>
    </a>
  </section>
</template>
