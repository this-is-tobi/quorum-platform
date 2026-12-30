import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import BoxChain from './BoxChain.vue'
import ChainBox from './ChainBox.vue'

function chain() {
  return mount(BoxChain, {
    attrs: { 'aria-label': 'What it went through' },
    slots: { default: [
      '<ChainBox><template #title>First</template><p>one</p></ChainBox>',
      '<ChainBox joined><template #title>Second</template></ChainBox>',
    ].join('') },
    global: { components: { ChainBox } },
  })
}

describe('boxChain and chainBox', () => {
  it('are a list of boxes under the name the page gives, each with its title then its lines', () => {
    const list = chain().find('ol[role="list"]')

    expect(list.attributes('aria-label')).toBe('What it went through')
    const boxes = list.findAll(':scope > li')
    expect(boxes.map(box => box.find('p').text())).toEqual(['First', 'Second'])
    expect(boxes[0]!.findAll('p').map(line => line.text())).toEqual(['First', 'one'])
  })

  it('draws the line that arrives at a box only where it is joined to the one before, and hides it from a screen reader', () => {
    const boxes = chain().findAll('li')

    expect(boxes[0]!.find('[data-joint]').exists()).toBe(false)
    const joint = boxes[1]!.find('[data-joint]')
    expect(joint.attributes('aria-hidden')).toBe('true')
    expect(joint.text()).toBe('')
  })
})
