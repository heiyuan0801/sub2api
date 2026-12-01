import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'

import en from '@/i18n/locales/en/misc'
import zh from '@/i18n/locales/zh/misc'
import AdminPaymentDisputesView from '../AdminPaymentDisputesView.vue'

const { getDisputes, getDispute, getPaymentExceptions, resolveDispute } = vi.hoisted(() => ({
  getDisputes: vi.fn(),
  getDispute: vi.fn(),
  getPaymentExceptions: vi.fn(),
  resolveDispute: vi.fn()
}))

vi.mock('@/api/admin/payment', () => {
  const api = { getDisputes, getDispute, getPaymentExceptions, resolveDispute }
  return { adminPaymentAPI: api, default: api }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() })
}))

const now = '2026-12-01T10:00:00Z'
const dispute = {
  id: 9,
  stripe_dispute_id: 'du_fixture',
  provider_instance_id: 1,
  status: 'needs_response',
  match_status: 'matched',
  restricted: true,
  restriction_override: 'restrict',
  amount_major: 10,
  currency: 'usd',
  reason: 'fraudulent',
  charge_id: 'ch_fixture',
  payment_intent_id: 'pi_fixture',
  alert_status: 'failed',
  alert_error: 'SMTP delivery failed\ncontext deadline exceeded',
  updated_at: now
}

const SelectStub = {
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  template: `
    <select :value="modelValue" @change="$emit('update:modelValue', $event.target.value); $emit('change', $event.target.value)">
      <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
    </select>
  `
}

async function mountView(path = '/admin/orders/disputes', locale = 'zh') {
  const i18n = createI18n({
    legacy: false,
    locale,
    fallbackLocale: 'en',
    missingWarn: false,
    fallbackWarn: false,
    messages: { zh, en }
  })
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/admin/orders/disputes', component: AdminPaymentDisputesView },
      { path: '/admin/orders', component: { template: '<div />' } }
    ]
  })
  await router.push(path)
  return mount(AdminPaymentDisputesView, {
    global: {
      plugins: [i18n, router],
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Select: SelectStub,
        Pagination: true,
        Teleport: true
      }
    }
  })
}

enableAutoUnmount(afterEach)

describe('AdminPaymentDisputesView localization', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getDisputes.mockResolvedValue({ data: { items: [dispute], total: 1 } })
    const detail = {
      dispute,
      events: [{
        event_type: 'charge.dispute.funds_withdrawn',
        stripe_event_id: 'evt_fixture',
        status: 'under_review',
        created_at: now
      }],
      actions: [{
        id: 1,
        action: 'retry_alert',
        reason: '管理员填写的原始备注',
        actor_id: 51,
        created_at: now
      }]
    }
    getDispute.mockResolvedValue({ data: detail })
    resolveDispute.mockResolvedValue({ data: detail })
    const exception = {
      id: 10,
      reason: 'payment_after_expiry',
      stripe_event_id: 'evt_expired',
      payment_intent_id: 'pi_expired',
      charge_id: 'ch_expired',
      provider_instance_id: 1,
      amount: 10,
      currency: 'usd',
      livemode: false,
      created_at: now
    }
    getPaymentExceptions.mockResolvedValue({
      data: { items: [exception, { ...exception, id: 11, reason: 'future_exception_reason' }], total: 2 }
    })
  })

  it('localizes the dispute list, detail and history while retaining request codes and Stripe IDs', async () => {
    const wrapper = await mountView()
    await flushPromises()

    expect(wrapper.get('tbody').text()).toContain('待回应')
    expect(wrapper.get('tbody').text()).toContain('涉嫌欺诈')
    expect(wrapper.get('tbody').text()).toContain('人工设置：强制限制')
    expect(wrapper.get('tbody').text()).toContain('du_fixture')
    expect(wrapper.get('tbody').text()).not.toContain('needs_response')

    const filter = wrapper.get('select')
    expect(filter.get('option[value="prevented"]').text()).toBe('拒付已拦截')
    await filter.setValue('needs_response')
    await flushPromises()
    expect(getDisputes).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'needs_response' }))

    await wrapper.get('[data-testid="dispute-open-detail"]').trigger('click')
    await flushPromises()
    const detail = wrapper.get('[aria-label="Stripe 争议详情"]')
    expect(detail.text()).toContain('扣款 ID')
    expect(detail.text()).toContain('支付意向 ID')
    expect(detail.text()).toContain('扣回争议款项')
    expect(detail.text()).toContain('审核中')
    expect(detail.text()).toContain('重试告警通知')
    expect(detail.text()).toContain('SMTP 邮件发送失败')
    expect(detail.text()).toContain('邮件发送超时')
    expect(detail.text()).toContain('管理员填写的原始备注')
    expect(detail.text()).toContain('evt_fixture')
    expect(detail.text()).not.toContain('charge.dispute.funds_withdrawn')

    await detail.get('select').setValue('retry_alert')
    await detail.get('textarea').setValue('处理依据')
    await detail.get('form').trigger('submit')
    expect(resolveDispute).toHaveBeenCalledWith(9, { action: 'retry_alert', reason: '处理依据' })
  })

  it('localizes known exception reasons and ID labels, and retains unknown codes', async () => {
    const wrapper = await mountView('/admin/orders/disputes?tab=exceptions')
    await flushPromises()

    const table = wrapper.get('tbody')
    expect(table.text()).toContain('订单过期后支付')
    expect(table.text()).toContain('事件 ID evt_expired')
    expect(table.text()).toContain('支付意向 ID pi_expired')
    expect(table.text()).toContain('扣款 ID ch_expired')
    expect(table.text()).toContain('future_exception_reason')
    expect(table.text()).not.toContain('payment_after_expiry')

    await wrapper.get('select').setValue('payment_after_expiry')
    expect(getPaymentExceptions).toHaveBeenLastCalledWith(expect.objectContaining({ reason: 'payment_after_expiry' }))
  })

  it('uses English labels in the English locale', async () => {
    const wrapper = await mountView('/admin/orders/disputes', 'en')
    await flushPromises()

    expect(wrapper.get('tbody').text()).toContain('Needs response')
    expect(wrapper.get('tbody').text()).toContain('Suspected fraud')
    expect(wrapper.get('tbody').text()).toContain('du_fixture')
  })
})
