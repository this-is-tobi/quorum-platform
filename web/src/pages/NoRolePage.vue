<script setup lang="ts">
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { useSignOut } from '~/composables/useSignOut'
import { signOutLabel } from '~/lib/words/shell'

/**
 * Where a person who is signed in and holds no role is shown who they are, and what an
 * admin needs to give them one (Decision 34). The page has no menu around it, so it holds the way out.
 */
const { me } = useSession()
const { signOut } = useSignOut()
</script>

<template>
  <section v-if="me">
    <h1 class="text-2xl font-semibold">
      No role yet
    </h1>
    <p class="mt-2">
      You are signed in as <ShownText :text="me.name" />, and this organization gives you no role yet.
    </p>
    <p class="mt-2">
      An admin can give you one; they need your identity: <ShownText :text="`${me.issuerHost} · ${me.subject}`" />.
    </p>
    <p v-if="me.noAdmin" class="mt-4 rounded-md border border-border bg-card p-3 text-sm">
      No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart's bootstrapAdmin.subject).
    </p>
    <Button type="button" variant="outline" class="mt-4" @click="signOut">
      {{ signOutLabel }}
    </Button>
  </section>
</template>
