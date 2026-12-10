<script setup lang="ts">
import { Info } from '@lucide/vue'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import CopyButton from '~/components/CopyButton.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { useSession } from '~/composables/useSession'
import { useSignOut } from '~/composables/useSignOut'
import { copyYourIdentity, identity } from '~/lib/words/settings'
import { checkAgainLabel, signOutLabel } from '~/lib/words/shell'

/**
 * Where a person who is signed in and holds no role is shown who they are, and what an
 * admin needs to give them one (the design's 5.10). The page has no menu around it, so it holds the way out. An admin
 * may give the role while the page is open: `Check again`, and the tab regaining the focus, read who is signed in
 * again, and the page is left for the overview once a role is held (or for the sign-in, which the router's guard
 * picks, when the session ended). A read that is under way is not asked again. The identity is whole and selectable with
 * one click, with a `Copy` for the person to hand it to the admin.
 */
const router = useRouter()
const session = useSession()
const { me } = session
const { signOut } = useSignOut()

let checking = false
const busy = ref(false)

async function checkAgain() {
  if (checking) {
    return
  }
  checking = true
  busy.value = true
  try {
    await session.reload()
    if (me.value === null || me.value.role !== '') {
      await router.push('/')
    }
  } finally {
    checking = false
    busy.value = false
  }
}

// The focus comes back to the window when a person returns from the admin who gave the role, or from another tab.
onMounted(() => window.addEventListener('focus', checkAgain))
onBeforeUnmount(() => window.removeEventListener('focus', checkAgain))
</script>

<template>
  <section v-if="me" class="flex flex-col gap-4">
    <h1 class="text-xl font-semibold tracking-tight">
      No role yet
    </h1>
    <p>
      You are signed in as <ShownText :text="me.name" />, and this organization gives you no role yet.
    </p>
    <p>
      An admin can give you one; they need your identity: <ShownText :text="identity(me.issuerHost, me.subject)" class="bg-muted rounded-sm px-1 py-0.5 font-mono text-sm wrap-anywhere select-all" />. <CopyButton :text="identity(me.issuerHost, me.subject)" :name="copyYourIdentity" />
    </p>
    <p v-if="me.noAdmin" class="bg-muted flex items-start gap-3 rounded-lg border px-4 py-3 text-sm">
      <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span>No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart's bootstrapAdmin.subject).</span>
    </p>
    <div class="flex flex-wrap gap-2">
      <Button type="button" :aria-busy="busy" @click="checkAgain">
        {{ checkAgainLabel }}
      </Button>
      <Button type="button" variant="outline" @click="signOut">
        {{ signOutLabel }}
      </Button>
    </div>
  </section>
</template>
