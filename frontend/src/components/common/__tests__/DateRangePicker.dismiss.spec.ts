import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import DateRangePicker from '../DateRangePicker.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }))
let wrapper: ReturnType<typeof mount<typeof DateRangePicker>>
beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(new Date(2026, 8, 13, 12)) })
afterEach(() => {
  wrapper?.unmount()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

function findInViewDayCell(panelIndex: number, day: number): HTMLElement {
  const panels = document.body.querySelectorAll<HTMLElement>('.arco-panel-date')
  const cells = [...panels[panelIndex].querySelectorAll<HTMLElement>('.arco-picker-cell-in-view .arco-picker-date')]
  const match = cells.find((cell) => cell.textContent?.trim() === String(day))
  expect(match, `day ${day} not found in panel ${panelIndex}`).toBeDefined()
  return match!
}

async function chooseCalendarDraft() {
  wrapper = mount(DateRangePicker, {
    attachTo: document.body,
    props: {
      startDate: '2026-09-13', endDate: '2026-09-13',
      'onUpdate:startDate': (startDate: string) => { void wrapper.setProps({ startDate }) },
      'onUpdate:endDate': (endDate: string) => { void wrapper.setProps({ endDate }) },
    },
  })
  await wrapper.get('.date-picker-trigger').trigger('click')
  await nextTick()
  // Pick a draft range (Sep 7 -> Sep 13) in Arco's calendar without clicking Confirm yet.
  findInViewDayCell(0, 7).click()
  await nextTick()
  findInViewDayCell(0, 13).click()
  await nextTick()
}

describe('DateRangePicker unapplied changes', () => {
  it('discards an unapplied shortcut and consumes Escape', async () => {
    await chooseCalendarDraft()
    const shortcuts = [...document.body.querySelectorAll<HTMLButtonElement>('.arco-picker-shortcuts button')]
    shortcuts.find(button => button.textContent?.trim() === 'dates.yesterday')!.click()
    await nextTick()
    expect(wrapper.emitted('change')).toBeUndefined()
    const escape = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    wrapper.get('.date-picker-trigger').element.dispatchEvent(escape)
    await nextTick()
    expect(escape.defaultPrevented).toBe(true)
    expect(wrapper.emitted('change')).toBeUndefined()
    expect(wrapper.get('.date-picker-trigger').text()).toContain('dates.today')
  })

  it.each(['outside', 'escape', 'toggle'])('discards draft dates when dismissed with %s', async (method) => {
    await chooseCalendarDraft()
    if (method === 'outside') {
      document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      document.body.click()
    } else if (method === 'escape') {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    } else {
      await wrapper.get('.date-picker-trigger').trigger('click')
    }
    await nextTick()
    expect(wrapper.emitted('change')).toBeUndefined()
    expect(wrapper.get('.date-picker-trigger').text()).toContain('dates.today')

    await wrapper.get('.date-picker-trigger').trigger('click')
    await nextTick()
    const selectedDays = [...document.body.querySelectorAll<HTMLElement>('.arco-panel-date')[0]
      .querySelectorAll<HTMLElement>('.arco-picker-cell-range-start .arco-picker-date-value')]
      .map((el) => el.textContent?.trim())
    expect(selectedDays).toEqual(['13'])
  })

  it('retains a newly applied range after confirming in Arco calendar', async () => {
    await chooseCalendarDraft()
    const confirmBtn = document.body.querySelector<HTMLButtonElement>('.arco-picker-btn-confirm')
    expect(confirmBtn).not.toBeNull()
    confirmBtn!.click()
    await nextTick()
    expect(wrapper.emitted('change')).toEqual([[{ startDate: '2026-09-07', endDate: '2026-09-13', preset: '7days' }]])
    expect(wrapper.get('.date-picker-trigger').text()).toContain('dates.last7Days')

    await wrapper.get('.date-picker-trigger').trigger('click')
    await nextTick()
    const rangeEndpoints = [...document.body.querySelectorAll<HTMLElement>('.arco-panel-date')[0]
      .querySelectorAll<HTMLElement>('.arco-picker-cell-range-start .arco-picker-date-value, .arco-picker-cell-range-end .arco-picker-date-value')]
      .map((el) => el.textContent?.trim())
    expect(rangeEndpoints).toEqual(['7', '13'])
  })
})
