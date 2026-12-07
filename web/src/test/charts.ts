import type { Component } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'

const page = { render: () => null }

/** A router for the specs of the graphs: the routes their links name, and no route across projects, as before task 13. */
function graphRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page },
      { path: '/projects/:project', name: 'dashboard', component: page },
      { path: '/projects/:project/findings', name: 'queue', component: page },
      { path: '/projects/:project/runs/:run', name: 'run', component: page },
      { path: '/upload', name: 'upload-chooser', component: page },
    ],
  })
}

/** Mounts a graph in the document, with the graph's router, and waits until its read is answered. */
export async function mountGraph(component: Component, props: Record<string, unknown>) {
  const router = graphRouter()
  await router.push('/')
  const wrapper = mount(component, { props, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return wrapper
}
