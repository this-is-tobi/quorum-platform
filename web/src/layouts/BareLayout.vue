<script setup lang="ts">
import { useDocumentTitle } from '~/composables/useDocumentTitle'

/**
 * The frame of the pages a person sees before they have a role (Decision 16): the sign-in pages and the
 * no-role page, one centred column on the page's ground with no sheet and no bar, since there is nothing
 * of the organization to show yet. It starts near the top rather than in the middle, so that in a short window
 * it is reached by scrolling down alone. The page is its main region.
 */
useDocumentTitle()
</script>

<template>
  <main id="main" tabindex="-1" class="flex min-h-svh flex-col items-center bg-background px-6 pt-[9vh] pb-10 text-center cramped:px-2">
    <div class="w-full max-w-lg">
      <slot />
    </div>
  </main>
</template>
