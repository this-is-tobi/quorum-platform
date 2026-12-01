import { createRouter, createWebHistory } from 'vue-router'
import WelcomePage from '~/pages/WelcomePage.vue'

/**
 * The app's routes. The shell answers every path that is not the API's, the
 * sign-in's or an asset, so the router decides what a path shows. This version has
 * one page, and a path it does not know shows it too: the other pages arrive with
 * the next tasks.
 */
export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/:path(.*)*', name: 'welcome', component: WelcomePage },
  ],
})
