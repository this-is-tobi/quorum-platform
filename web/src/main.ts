import { createApp } from 'vue'
import App from '~/App.vue'
import { onSessionEnded } from '~/lib/api'
import { openSignInWhenTheSessionEnds, router } from '~/router'
import '~/styles/main.css'

openSignInWhenTheSessionEnds(router, onSessionEnded)
createApp(App).use(router).mount('#app')
