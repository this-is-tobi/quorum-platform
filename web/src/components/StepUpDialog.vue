<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ShownText from '~/components/ShownText.vue'
import { Button, buttonVariants } from '~/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { api, ApiProblem } from '~/lib/api'
import { failureWords, problemTitle } from '~/lib/words/problems'
import { confirmHref, stepUpWords } from '~/lib/words/step-up'

/**
 * The dialog that asks a person to confirm it is them before they change who can do what, once for the whole app: at the identity
 * provider by a link, which is a navigation, and on one machine by a new code of its console, typed on the sign-in page. The way
 * on takes the focus, and `Cancel` gives it back to the control the act was asked from.
 */
const route = useRoute()
const router = useRouter()
const { me } = useSession()
const { asking, backToControl, leave } = useStepUp()

const words = computed(() => me.value?.stepUp.how === 'code' ? stepUpWords.code : stepUpWords.provider)
const refusal = ref('')
const busy = ref(false)
watch(asking, () => {
  refusal.value = ''
})
// The browser's Back leaves the page the act was asked on, and the question with it.
watch(() => route.fullPath, () => {
  asking.value = false
})

const link = useTemplateRef<HTMLAnchorElement>('linkElement')
const button = useTemplateRef<{ $el: HTMLButtonElement }>('buttonElement')
async function focusTheWayOn(event: Event) {
  event.preventDefault()
  await nextTick()
  ;(link.value ?? button.value?.$el)?.focus()
}
function giveFocusBack(event: Event) {
  if (backToControl()) {
    event.preventDefault()
  }
}

async function getCode() {
  busy.value = true
  refusal.value = ''
  try {
    await api.POST('/auth/local/code').catch((error: unknown) => {
      // A code printed less than a minute ago is on the console still.
      if (!(error instanceof ApiProblem && error.code === 'auth.code-too-soon')) {
        throw error
      }
    })
    const back = route.fullPath
    leave(back)
    await router.push({ name: 'sign-in-local', query: { 'step-up': 'true', return: back } })
  } catch (error) {
    refusal.value = error instanceof ApiProblem ? problemTitle(error) : failureWords('The platform did not answer', error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="asking">
    <DialogContent @open-auto-focus="focusTheWayOn" @close-auto-focus="giveFocusBack">
      <DialogHeader>
        <DialogTitle>{{ stepUpWords.title }}</DialogTitle>
        <DialogDescription>{{ stepUpWords.why }} {{ words.then }}</DialogDescription>
      </DialogHeader>
      <p v-if="refusal" role="alert" class="text-destructive text-sm">
        <ShownText :text="refusal" />
      </p>
      <DialogFooter>
        <Button type="button" variant="outline" @click="asking = false">
          {{ stepUpWords.cancel }}
        </Button>
        <Button v-if="me?.stepUp.how === 'code'" ref="buttonElement" type="button" :busy="busy" @click="getCode">
          {{ words.go }}
        </Button>
        <a v-else ref="linkElement" :href="confirmHref(route.fullPath)" class="hover:no-underline" :class="[buttonVariants()]" @click="leave(route.fullPath)">
          {{ words.go }}
        </a>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
