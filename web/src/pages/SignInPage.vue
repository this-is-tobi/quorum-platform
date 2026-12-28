<script setup lang="ts">
import { CircleAlert, Info } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { buttonVariants } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { asksToConfirm } from '~/composables/useStepUp'
import { firstRunWords } from '~/lib/words/first-run'
import { returnPath, signInNotice } from '~/lib/words/sign-in'
import { confirmHref, stepUpWords } from '~/lib/words/step-up'

/**
 * The sign-in page of the OIDC mode (Decision 34): the one button that begins the
 * sign-in at the identity provider, and, when the address says one went wrong, what, in an alert above the button: a failure is
 * destructive, a session that ended is not. A person who is signed in is here because they were asked to confirm it is them and were
 * not taken at it: the page says why, and leads to another try and back to where they were.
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
  <section>
    <h1 class="qp-title">
      {{ confirms ? stepUpWords.title : 'Sign in to quorum-platform' }}
    </h1>
    <p class="mt-1 text-sm text-muted-foreground">
      {{ confirms ? stepUpWords.why : firstRunWords.line }}
    </p>
    <Alert v-if="notice" :variant="ended ? 'default' : 'destructive'" class="mt-4" :class="!ended && '*:data-[slot=alert-description]:text-destructive'">
      <Info v-if="ended" aria-hidden="true" />
      <CircleAlert v-else aria-hidden="true" />
      <AlertDescription>
        <ShownText :text="notice" />
      </AlertDescription>
    </Alert>
    <div v-if="confirms" class="mt-6 flex flex-wrap gap-2">
      <a :href="confirmHref(back)" class="hover:no-underline" :class="[buttonVariants()]">{{ stepUpWords.provider.go }}</a>
      <RouterLink :to="back" class="text-foreground hover:no-underline" :class="[buttonVariants({ variant: 'outline' })]">
        {{ stepUpWords.goBack }}
      </RouterLink>
    </div>
    <a v-else :href="login" class="mt-6 w-full hover:no-underline" :class="[buttonVariants()]">
      Sign in with <ShownText :text="config?.issuerHost ?? ''" />
    </a>
  </section>
</template>
