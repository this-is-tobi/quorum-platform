import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { Tabs, TabsList, TabsTrigger } from '.'

const tabs = defineComponent({
  render: () => h(Tabs, { modelValue: 'all' }, { default: () => h(TabsList, null, { default: () => [h(TabsTrigger, { value: 'all' }, { default: () => 'All' }), h(TabsTrigger, { value: 'mine' }, { default: () => 'Mine' })] }) }),
})

describe('tabsTrigger', () => {
  it('is a quiet pill in a list with no track, the selected one told by its edge and its weight', () => {
    const wrapper = mount(tabs)
    const list = wrapper.get('[data-slot="tabs-list"]').classes()
    const trigger = wrapper.get('[data-slot="tabs-trigger"]').classes()

    expect(list.filter(name => name.startsWith('bg-'))).toEqual([])
    expect(trigger).toEqual(expect.arrayContaining(['rounded-full', 'border-transparent', 'text-muted-foreground', 'data-[state=active]:border-input', 'data-[state=active]:bg-card', 'data-[state=active]:font-[650]']))
    expect(trigger.filter(name => /shadow|ring|bg-input|bg-background/.test(name))).toEqual([])
  })
})
