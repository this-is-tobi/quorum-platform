<script setup lang="ts">
import ShownText from '~/components/ShownText.vue'
import { useSession } from '~/composables/useSession'

/**
 * Where a person who is signed in and holds no role is shown who they are, and what an
 * admin needs to give them one (Decision 34).
 */
const { me } = useSession()
</script>

<template>
  <section v-if="me" class="mx-auto max-w-2xl py-8">
    <h1 class="text-2xl font-semibold">
      No role yet
    </h1>
    <p class="mt-2">
      You are signed in as <ShownText :text="me.name" />, and this organization gives you no role yet.
    </p>
    <p class="mt-2">
      An admin can give you one; they need your identity: <ShownText :text="`${me.issuerHost} · ${me.subject}`" />.
    </p>
    <p v-if="me.noAdmin" class="mt-4 rounded border border-border bg-surface p-3 text-sm">
      No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart's bootstrapAdmin.subject).
    </p>
  </section>
</template>
