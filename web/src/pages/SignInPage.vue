<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { buttonVariants } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { returnPath, signInNotice } from '~/lib/words/sign-in'

/**
 * The sign-in page of the OIDC mode (Decision 34): the one button that begins the
 * sign-in at the identity provider, and, when the address says one went wrong, what.
 */
const route = useRoute()
const { config } = useSession()

const notice = computed(() => signInNotice(route.query))
const login = computed(() => `/auth/login?return=${encodeURIComponent(returnPath(route.query.return))}`)
</script>

<template>
  <section class="mx-auto max-w-2xl py-8">
    <h1 class="text-2xl font-semibold">
      Sign in to quorum-platform
    </h1>
    <p class="mt-2 text-muted-foreground">
      Your organization's findings, kept across runs and triaged.
    </p>
    <p v-if="notice" role="alert" class="mt-4 rounded-md border border-border bg-card p-3 text-sm">
      <ShownText :text="notice" />
    </p>
    <p class="mt-6">
      <a :href="login" class="hover:no-underline" :class="[buttonVariants()]">
        Sign in with <ShownText :text="config?.issuerHost ?? ''" />
      </a>
    </p>
  </section>
</template>
