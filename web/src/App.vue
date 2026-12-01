<script setup lang="ts">
import { ConfigProvider } from 'reka-ui'
import { RouterView } from 'vue-router'
import DefaultLayout from '~/layouts/DefaultLayout.vue'

// Reka's Select renders a <style> element, which the policy lets run only with
// the page's nonce. Vite's runtime reads the nonce from the meta tag it writes, for
// the tags it adds; Reka is handed it here, once, for its own.
const nonce = (document.querySelector('meta[property="csp-nonce"]') as HTMLMetaElement | null)?.nonce
</script>

<template>
  <ConfigProvider :nonce="nonce">
    <DefaultLayout>
      <RouterView />
    </DefaultLayout>
  </ConfigProvider>
</template>
