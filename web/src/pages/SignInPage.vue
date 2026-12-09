<script setup lang="ts">
import { CircleAlert, Info } from '@lucide/vue'
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Alert, AlertDescription } from '~/components/ui/alert'
import { buttonVariants } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { firstRunWords } from '~/lib/words/first-run'
import { returnPath, signInNotice } from '~/lib/words/sign-in'

/**
 * The sign-in page of the OIDC mode (Decision 34): the one button that begins the
 * sign-in at the identity provider, and, when the address says one went wrong, what, in an alert above the button: a failure is
 * destructive, a session that ended is not.
 */
const route = useRoute()
const { config } = useSession()

const notice = computed(() => signInNotice(route.query))
const ended = computed(() => route.query.ended !== undefined)
const login = computed(() => `/auth/login?return=${encodeURIComponent(returnPath(route.query.return))}`)
</script>

<template>
  <section>
    <h1 class="text-xl font-semibold tracking-tight">
      Sign in to quorum-platform
    </h1>
    <p class="mt-1 text-sm text-muted-foreground">
      {{ firstRunWords.line }}
    </p>
    <Alert v-if="notice" :variant="ended ? 'default' : 'destructive'" class="mt-4">
      <Info v-if="ended" aria-hidden="true" />
      <CircleAlert v-else aria-hidden="true" />
      <AlertDescription>
        <ShownText :text="notice" />
      </AlertDescription>
    </Alert>
    <a :href="login" class="mt-6 w-full hover:no-underline" :class="[buttonVariants()]">
      Sign in with <ShownText :text="config?.issuerHost ?? ''" />
    </a>
  </section>
</template>
