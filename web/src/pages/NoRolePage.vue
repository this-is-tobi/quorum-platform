<script setup lang="ts">
import { Info } from '@lucide/vue'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import CopyButton from '~/components/CopyButton.vue'
import DoorSeats from '~/components/DoorSeats.vue'
import ShownText from '~/components/ShownText.vue'
import { Button } from '~/components/ui/button'
import { holdsRole, useSession } from '~/composables/useSession'
import { useSignOut } from '~/composables/useSignOut'
import { copyYourIdentity, identity } from '~/lib/words/settings'
import { checkAgainLabel, signOutLabel, stillNoRole } from '~/lib/words/shell'

/**
 * Where a person who is signed in and holds no role is shown who they are, and what an
 * admin needs to give them one (the design's 5.10). The page has no menu around it, so it holds the way out. An admin
 * may give the role while the page is open: `Check again`, and the tab regaining the focus, read who is signed in
 * again, and the page is left for the projects page once a role is held (or for the sign-in, which the router's guard
 * picks, when the session ended). A person who asked is told when there is still none, and one who came back to the tab is
 * not. A read that is under way is not asked again. The identity is on a line of its own, whole and selectable with
 * one click, and `Copy`, to hand it to the admin, is the first of the page's buttons.
 */
const router = useRouter()
const session = useSession()
const { me } = session
const { signOut } = useSignOut()

let checking = false
const busy = ref(false)
const answer = ref('')

async function checkAgain(asked: boolean) {
  if (checking) {
    return
  }
  checking = true
  busy.value = true
  answer.value = ''
  try {
    await session.reload()
    if (me.value === null || holdsRole(me.value)) {
      await router.push('/')
    } else if (asked) {
      answer.value = stillNoRole
    }
  } finally {
    checking = false
    busy.value = false
  }
}

// The focus comes back to the window when a person returns from the admin who gave the role, or from another tab.
const onFocus = () => void checkAgain(false)
onMounted(() => window.addEventListener('focus', onFocus))
onBeforeUnmount(() => window.removeEventListener('focus', onFocus))
</script>

<template>
  <section v-if="me" class="flex flex-col items-center">
    <DoorSeats />
    <h1 class="qp-title mt-13">
      No role yet
    </h1>
    <p class="mt-3 max-w-[34em] text-base text-muted-foreground">
      You are signed in as <ShownText :text="me.name" />, and this organization gives you no role yet.
    </p>
    <!-- The full stop closes the sentence for a screen reader, which the eye reads off the identity's own line. -->
    <p class="mt-2 max-w-full text-base text-muted-foreground">
      An admin can give you one; they need your identity:
      <ShownText :text="identity(me.issuerHost, me.subject)" class="mx-auto mt-3 block w-fit max-w-full font-mono text-[0.9375rem] text-foreground wrap-anywhere select-all" />
      <span class="sr-only">.</span>
    </p>
    <p v-if="me.noAdmin" class="qp-sheet mt-6.5 flex max-w-[34em] items-start gap-3.5 px-7 py-[1.375rem] text-left text-[0.9375rem]">
      <Info class="mt-0.5 size-[1.125rem] shrink-0" aria-hidden="true" />
      <span class="min-w-0 wrap-anywhere">No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart's bootstrapAdmin.subject).</span>
    </p>
    <div class="mt-6.5 flex max-w-full flex-wrap items-center justify-center gap-2.5">
      <CopyButton :text="identity(me.issuerHost, me.subject)" :name="copyYourIdentity" variant="default" size="xl" below />
      <Button type="button" variant="outline" :busy="busy" @click="checkAgain(true)">
        {{ checkAgainLabel }}
      </Button>
      <Button type="button" variant="outline" @click="signOut">
        {{ signOutLabel }}
      </Button>
    </div>
    <p role="status" class="mt-2 min-h-5 text-sm text-muted-foreground">
      {{ answer }}
    </p>
  </section>
</template>
