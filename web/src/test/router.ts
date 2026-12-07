import { createMemoryHistory, createRouter } from 'vue-router'

/** A router for the specs of components that link: it matches every path, so any `to` resolves to its own address. */
export function anyPathRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:rest(.*)*', component: { render: () => null } }],
  })
}
