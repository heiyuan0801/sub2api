import { enableAutoUnmount, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import DateRangePicker from '../DateRangePicker.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: ref('en') }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(new Date(2026, 8, 30, 23, 59)) })
afterEach(() => {
  vi.useRealTimers()
})

function isDayDisabledInPanel(panelIndex: number, day: number): boolean {
  const panels = document.body.querySelectorAll<HTMLElement>('.arco-panel-date')
  const cells = [...panels[panelIndex].querySelectorAll<HTMLElement>('.arco-picker-cell-in-view')]
  const match = cells.find((cell) => cell.querySelector('.arco-picker-date-value')?.textContent?.trim() === String(day))
  expect(match, `day ${day} not found in panel ${panelIndex}`).toBeDefined()
  return match!.classList.contains('arco-picker-cell-disabled')
}

async function reopenNextDay() {
  const w = mount(DateRangePicker, {
    attachTo: document.body,
    props: { startDate: '2026-09-30', endDate: '2026-09-30' },
    global: { stubs: { Icon: true } }
  })
  await w.get('.date-picker-trigger').trigger('click')
  await nextTick()
  // Panel 0 = September 2026, Panel 1 = October 2026. On Sep 30 23:59, tomorrow is Oct 1.
  expect(isDayDisabledInPanel(1, 1)).toBe(false)
  expect(isDayDisabledInPanel(1, 2)).toBe(true)

  await w.get('.date-picker-trigger').trigger('click')
  await nextTick()
  vi.setSystemTime(new Date(2026, 9, 1, 0, 1))
  await w.get('.date-picker-trigger').trigger('click')
  await nextTick()
  return w
}

describe('date presets after midnight', () => {
  it.each([
    ['dates.today', '2026-10-01'],
    ['dates.last7Days', '2026-09-25'],
    ['dates.thisMonth', '2026-10-01'],
  ])('refreshes %s when the page stays mounted overnight', async (label, startDate) => {
    const w = await reopenNextDay()
    const shortcuts = [...document.body.querySelectorAll<HTMLButtonElement>('.arco-picker-shortcuts button')]
    const btn = shortcuts.find((b) => b.textContent?.trim() === label)
    expect(btn).toBeDefined()
    btn!.click()
    await nextTick()
    expect(w.emitted('change')).toBeUndefined()
    document.body.querySelector<HTMLButtonElement>('.arco-picker-btn-confirm')!.click()
    await nextTick()
    expect(w.emitted('change')?.[0]?.[0]).toMatchObject({ startDate, endDate: '2026-10-01' })
  })

  it('updates the maximum selectable date when reopened', async () => {
    await reopenNextDay()
    // After midnight on Oct 1 00:01, tomorrow advances to Oct 2 (enabled) and Oct 3 is disabled.
    expect(isDayDisabledInPanel(1, 2)).toBe(false)
    expect(isDayDisabledInPanel(1, 3)).toBe(true)
  })
})
