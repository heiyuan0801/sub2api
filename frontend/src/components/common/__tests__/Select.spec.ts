import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

import Select from '../Select.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const originalInnerWidth = window.innerWidth
let unmountWrapper: (() => void) | undefined

const setViewportWidth = (width: number) => {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    value: width,
  })
}

const mockTriggerRect = (left: number, width: number) => {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
    x: left,
    y: 20,
    top: 20,
    right: left + width,
    bottom: 60,
    left,
    width,
    height: 40,
    toJSON: () => ({}),
  })
}

const getOpenDropdown = () =>
  document.body.querySelector<HTMLElement>('.s2a-select-dropdown')

const openSelect = async () => {
  const wrapper = mount(Select, {
    attachTo: document.body,
    props: {
      modelValue: null,
      options: [
        {
          value: 'example',
          label: 'very-long-unbroken-option-value-that-must-not-overflow',
        },
      ],
    },
  })
  unmountWrapper = () => wrapper.unmount()

  await wrapper.get('.select-trigger').trigger('click')
  await nextTick()

  return getOpenDropdown()
}

afterEach(() => {
  unmountWrapper?.()
  unmountWrapper = undefined
  document.body.innerHTML = ''
  setViewportWidth(originalInnerWidth)
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('Select dropdown viewport constraints', () => {
  it('preserves the 200px minimum width when space is available in Arco dropdown', async () => {
    setViewportWidth(1024)
    mockTriggerRect(20, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.querySelector('.arco-select-dropdown')).not.toBeNull()
    expect(dropdown?.style.minWidth).toBe('200px')
    expect(dropdown?.style.maxWidth).toBe('996px')
  })

  it('shrinks the minimum width to fit near the right viewport edge', async () => {
    setViewportWidth(320)
    mockTriggerRect(220, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.minWidth).toBe('92px')
    expect(dropdown?.style.maxWidth).toBe('92px')
  })

  it('clamps dropdown width when the trigger starts left of the viewport', async () => {
    setViewportWidth(320)
    mockTriggerRect(-20, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.minWidth).toBe('200px')
    expect(dropdown?.style.maxWidth).toBe('304px')
  })

  it('clamps an offscreen-right trigger dropdown width to zero overflow', async () => {
    setViewportWidth(320)
    mockTriggerRect(400, 80)

    const dropdown = await openSelect()

    expect(dropdown).not.toBeNull()
    expect(dropdown?.style.minWidth).toBe('0px')
    expect(dropdown?.style.maxWidth).toBe('0px')
  })
})

describe('Select remote search', () => {
  const mountRemoteSelect = (props: Record<string, unknown> = {}) => {
    const wrapper = mount(Select, {
      attachTo: document.body,
      props: {
        modelValue: null,
        remote: true,
        options: [
          { value: 'alpha', label: 'Alpha account' },
          { value: 'beta', label: 'Beta account' },
        ],
        ...props,
      },
    })
    unmountWrapper = () => wrapper.unmount()
    return wrapper
  }

  const openDropdown = async () => {
    const dropdown = getOpenDropdown()
    expect(dropdown).not.toBeNull()
    return dropdown as HTMLElement
  }

  const typeSearchQuery = async (wrapper: ReturnType<typeof mount>, query: string) => {
    const input = wrapper.get<HTMLInputElement>('.arco-select-view-input').element
    input.value = query
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
  }

  it('emits debounced search events and skips local filtering in remote mode', async () => {
    vi.useFakeTimers()
    const wrapper = mountRemoteSelect()
    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()

    await typeSearchQuery(wrapper, 'zzz')

    // 防抖窗口内不触发。
    expect(wrapper.emitted('search')).toBeUndefined()
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toEqual([['zzz']])
    // 远程模式不做本地过滤：无命中的 query 下选项仍完整展示（由父组件更新 options）。
    const dropdown = await openDropdown()
    const labels = [...dropdown.querySelectorAll('.select-option-label')].map((el) => el.textContent?.trim())
    expect(labels).toContain('Alpha account')
    expect(labels).toContain('Beta account')
  })

  it('does not emit search when the dropdown closes and the query resets', async () => {
    vi.useFakeTimers()
    const wrapper = mountRemoteSelect()
    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()

    await typeSearchQuery(wrapper, 'hidden')

    // 关闭下拉：排队中的防抖定时器应被取消，也不应因 query 重置而尾随 emit。
    const input = wrapper.get<HTMLInputElement>('.arco-select-view-input').element
    const esc = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    input.dispatchEvent(esc)
    await nextTick()
    expect(esc.defaultPrevented).toBe(true)
    expect(input.getAttribute('aria-expanded')).toBe('false')
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toBeUndefined()
  })

  it('shows the loading text instead of empty text while loading with no options', async () => {
    const wrapper = mountRemoteSelect({ options: [], loading: true })
    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()

    const dropdown = await openDropdown()
    expect(dropdown.querySelector('.select-empty')?.textContent).toContain('common.loading')
  })

  it('keeps local filtering and emits nothing when remote is not set', async () => {
    vi.useFakeTimers()
    const wrapper = mount(Select, {
      attachTo: document.body,
      props: {
        modelValue: null,
        searchable: true,
        options: [
          { value: 'alpha', label: 'Alpha account', description: 'Primary cluster' },
          { value: 'beta', label: 'Beta account', description: 'Secondary' },
        ],
      },
    })
    unmountWrapper = () => wrapper.unmount()
    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()

    await typeSearchQuery(wrapper, 'primary')
    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.emitted('search')).toBeUndefined()
    const dropdown = await openDropdown()
    const labels = [...dropdown.querySelectorAll('.select-option-label')].map((el) => el.textContent?.trim())
    expect(labels).toEqual(['Alpha account'])
  })
})

describe('Select typed values, creatable, clearable, and accessibility', () => {
  it('distinguishes string, number, boolean, and null option values without coercion', async () => {
    const options = [
      { value: null, label: 'All items' },
      { value: 1, label: 'Number one' },
      { value: '1', label: 'String one' },
      { value: true, label: 'Boolean true' },
      { value: 'true', label: 'String true' },
    ]
    const wrapper = mount(Select, {
      attachTo: document.body,
      props: {
        modelValue: null,
        options,
        id: 'typed-select',
        ariaLabel: 'Typed picker',
        ariaDescribedby: 'typed-hint',
      },
    })
    unmountWrapper = () => wrapper.unmount()

    expect(wrapper.text()).toContain('All items')
    const input = wrapper.get<HTMLInputElement>('#typed-select')
    expect(input.attributes('aria-label')).toBe('Typed picker')
    expect(input.attributes('aria-describedby')).toBe('typed-hint')

    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()

    const rendered = [...document.body.querySelectorAll<HTMLElement>('.arco-select-option')]
    expect(rendered).toHaveLength(5)

    rendered[1].click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([1])
    expect(typeof wrapper.emitted('update:modelValue')?.[0]?.[0]).toBe('number')

    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()
    const reopened = [...document.body.querySelectorAll<HTMLElement>('.arco-select-option')]
    reopened[2].click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual(['1'])
    expect(typeof wrapper.emitted('update:modelValue')?.[1]?.[0]).toBe('string')

    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()
    const reopened2 = [...document.body.querySelectorAll<HTMLElement>('.arco-select-option')]
    reopened2[3].click()
    await nextTick()
    expect(wrapper.emitted('update:modelValue')?.[2]).toEqual([true])
    expect(typeof wrapper.emitted('update:modelValue')?.[2]?.[0]).toBe('boolean')
  })

  it('supports creatable fuzzy options and clearable reset to null', async () => {
    const wrapper = mount(Select, {
      attachTo: document.body,
      props: {
        modelValue: 'existing',
        searchable: true,
        creatable: true,
        creatablePrefix: 'Fuzzy',
        clearable: true,
        options: [{ value: 'existing', label: 'Existing' }],
      },
    })
    unmountWrapper = () => wrapper.unmount()

    await wrapper.get('.arco-select-view-clear-btn').trigger('click')
    await nextTick()
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([null])
    expect(wrapper.emitted('change')?.[0]).toEqual([null, null])

    await wrapper.get('.select-trigger').trigger('click')
    await nextTick()
    const input = wrapper.get<HTMLInputElement>('.arco-select-view-input').element
    input.value = 'custom-term'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()

    const firstOption = document.body.querySelector<HTMLElement>('.arco-select-option')
    expect(firstOption?.textContent).toContain('Fuzzy "custom-term"')
    firstOption!.click()
    await nextTick()

    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual(['custom-term'])
  })
})
