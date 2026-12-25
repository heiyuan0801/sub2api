import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AdminTicketsView from '../AdminTicketsView.vue'
import TicketChatWorkspace from '@/components/tickets/TicketChatWorkspace.vue'
import type { SupportTicket, SupportTicketDetailResponse } from '@/api/supportTickets'

const {
  listTickets,
  aiSettings,
  routingSettings,
  saveRouting,
  testRouting,
  saveAI,
  testAI,
  getTicket,
  replyTicket,
  closeTicket,
  getAttachment,
  showSuccess,
  showError,
} = vi.hoisted(() => ({
  listTickets: vi.fn(),
  aiSettings: vi.fn(),
  routingSettings: vi.fn(),
  saveRouting: vi.fn(),
  testRouting: vi.fn(),
  saveAI: vi.fn(),
  testAI: vi.fn(),
  getTicket: vi.fn(),
  replyTicket: vi.fn(),
  closeTicket: vi.fn(),
  getAttachment: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError, showInfo: vi.fn() }),
}))

vi.mock('@/api/supportTickets', async () => {
  const actual = await vi.importActual<typeof import('@/api/supportTickets')>('@/api/supportTickets')
  return {
    ...actual,
    adminTicketsAPI: {
      aiSettings, saveAI, testAI, routingSettings, saveRouting, testRouting,
      list: listTickets,
      getById: getTicket,
      reply: replyTicket,
      close: closeTicket,
      getAttachment,
    },
  }
})

const SelectStub = defineComponent({
  props: { modelValue: { type: String, default: '' }, options: { type: Array, default: () => [] } },
  emits: ['update:modelValue', 'change'],
  template: `
    <select :value="modelValue" @change="$emit('update:modelValue', $event.target.value); $emit('change', $event.target.value)">
      <option v-for="opt in options" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
    </select>
  `,
})

const PNG_BYTES = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00])
const makePngFile = (name = 'admin-shot.png') =>
  new File([PNG_BYTES], name, { type: 'image/png' })

const makeTicket = (overrides: Partial<SupportTicket> = {}): SupportTicket => ({
  id: 55,
  user_id: 901,
  subject: '502 on upstream call',
  request_id: 'client:req-55',
  status: 'open',
  created_at: '2026-12-01T08:00:00Z',
  updated_at: '2026-12-01T08:10:00Z',
  ...overrides,
})

const mountView = () =>
  mount(AdminTicketsView, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Select: SelectStub,
        Icon: true,
      },
    },
  })

enableAutoUnmount(afterEach)

describe('admin AdminTicketsView (inline chat workspace)', () => {
  let blobSeq = 0
  let revokeSpy: ReturnType<typeof vi.fn>
  const originalCreateObjectURL = URL.createObjectURL
  const originalRevokeObjectURL = URL.revokeObjectURL

  beforeEach(() => {
    vi.useRealTimers()
    blobSeq = 0
    URL.createObjectURL = vi.fn(() => `blob:admin-ticket-${++blobSeq}`) as typeof URL.createObjectURL
    revokeSpy = vi.fn()
    URL.revokeObjectURL = revokeSpy as typeof URL.revokeObjectURL
    Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
    Object.defineProperty(document, 'hidden', { value: false, configurable: true })

    for (const fn of [
      listTickets,
      getTicket,
      replyTicket,
      closeTicket,
      getAttachment,
      showSuccess,
      showError,
    ]) {
      fn.mockReset()
    }
    listTickets.mockResolvedValue({
      items: [makeTicket()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getAttachment.mockResolvedValue(new Blob([PNG_BYTES], { type: 'image/png' }))
  })

  afterEach(() => {
    vi.useRealTimers()
    URL.createObjectURL = originalCreateObjectURL
    URL.revokeObjectURL = originalRevokeObjectURL
  })

  it('refreshes pending routes without opening a ticket and stops when resolved', async () => {
    vi.useFakeTimers()
    listTickets.mockResolvedValueOnce({ items: [makeTicket({ ai_route: 'pending' })], total: 1 })
    listTickets.mockResolvedValueOnce({ items: [makeTicket({ ai_route: 'billing' })], total: 1 })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('tickets.routing.pending')
    await vi.advanceTimersByTimeAsync(4000)
    expect(wrapper.text()).toContain('tickets.routing.billing')
    await vi.advanceTimersByTimeAsync(8000)
    expect(listTickets).toHaveBeenCalledTimes(2)
  })

  it('shows and filters the staff routing queue and tests System One independently', async () => {
    const stored = { enabled: true, base_url: 'https://app.vllm-sr.ai/v1', model: 'vllm-sr/mobius-1', has_api_key: true }
    routingSettings.mockResolvedValueOnce(stored)
    testRouting.mockResolvedValueOnce({ choice: 'engineering', confidence: 0.9992 })
    saveRouting.mockResolvedValueOnce(stored)
    listTickets.mockResolvedValue({ items: [makeTicket({ ai_route: 'engineering' })], total: 1 })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-testid="admin-ticket-subject-55"]').text()).toContain('tickets.routing.engineering')
    await wrapper.get('[data-testid="admin-tickets-route-filter"]').setValue('engineering')
    await flushPromises()
    expect(listTickets).toHaveBeenLastCalledWith(expect.objectContaining({ route: 'engineering', page: 1 }))
    await wrapper.get('[data-testid="ticket-routing-settings"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector<HTMLInputElement>('#ticket-ai-url')!.disabled).toBe(true)
    document.body.querySelector<HTMLButtonElement>('[data-testid="ticket-ai-test"]')!.click()
    await flushPromises()
    const payload = { enabled: true, base_url: stored.base_url, model: stored.model }
    expect(testRouting).toHaveBeenCalledWith(payload)
    expect(saveRouting).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-testid="ticket-ai-tested"]')?.textContent).toContain('tickets.routing.tested')
    document.body.querySelector<HTMLFormElement>('[data-testid="ticket-ai-form"]')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    expect(saveRouting).toHaveBeenCalledWith(payload)
  })

  it('uses saved credentials only on the same endpoint and tests without saving', async () => {
    const stored = { enabled: true, base_url: 'https://api.example.test/v1', model: 'chat', has_api_key: true }
    aiSettings.mockResolvedValueOnce(stored)
    testAI.mockResolvedValueOnce(undefined)
    saveAI.mockResolvedValueOnce(stored)
    const wrapper = mountView()
    await wrapper.get('[data-testid="ticket-ai-settings"]').trigger('click')
    await flushPromises()
    const test = document.body.querySelector<HTMLButtonElement>('[data-testid="ticket-ai-test"]')!
    test.click()
    await flushPromises()
    expect(testAI).toHaveBeenCalledWith({ enabled: true, base_url: stored.base_url, model: 'chat' })
    expect(saveAI).not.toHaveBeenCalled()
    expect(document.body.querySelector('[data-testid="ticket-ai-tested"]')).not.toBeNull()
    const url = document.body.querySelector<HTMLInputElement>('#ticket-ai-url')!
    url.value = 'https://different.example.test/v1'
    url.dispatchEvent(new Event('input'))
    await flushPromises()
    test.click()
    await flushPromises()
    expect(testAI).toHaveBeenCalledTimes(1)
    expect(document.body.querySelector('[data-testid="ticket-ai-error"]')).not.toBeNull()
    const key = document.body.querySelector<HTMLInputElement>('#ticket-ai-key')!
    expect(key.type).toBe('password')
    key.value = 'test-only'
    key.dispatchEvent(new Event('input'))
    await flushPromises()
    document.body.querySelector<HTMLFormElement>('[data-testid="ticket-ai-form"]')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    expect(saveAI).toHaveBeenCalledWith({ enabled: true, base_url: url.value, model: 'chat', api_key: 'test-only' })
  })

  it('lists tickets with user_id, renders inline chat with authenticated attachments, sends staff reply with image, and closes ticket', async () => {
    getTicket.mockResolvedValueOnce({
      ticket: makeTicket(),
      messages: [
        {
          id: 1,
          role: 'user',
          body: 'Seeing <b>502</b> error',
          created_at: '2026-12-01T08:00:00Z',
          attachments: [
            { id: 301, file_name: 'user-502.png', content_type: 'image/png', size: 2048 },
          ],
        },
      ],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('.arco-drawer').exists()).toBe(false)
    expect(wrapper.get('[data-testid="admin-ticket-user-55"]').text()).toBe('#901')

    await wrapper.get('[data-testid="admin-ticket-open-55"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="ticket-detail-user-id"]').text().trim()).toBe('#901')
    expect(wrapper.get('[data-testid="ticket-message-1"]').attributes('data-sender')).toBe('other')
    const msg = wrapper.get('[data-testid="ticket-message-body"]')
    expect(msg.text()).toBe('Seeing <b>502</b> error')
    expect(msg.element.querySelector('b')).toBeNull()

    // Admin fetches attachment via /admin/support/tickets/:id/attachments/:attachmentId and previews it
    expect(getAttachment).toHaveBeenCalledWith(55, 301, expect.any(AbortSignal))
    const attBtn = wrapper.get('[data-testid="ticket-attachment-301"]')
    await attBtn.trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="ticket-image-preview-modal"]')).not.toBeNull()

    // Staff attaches screenshot + text reply -> answered
    const fileInput = wrapper.get('[data-testid="ticket-reply-file-input"]').element as HTMLInputElement
    Object.defineProperty(fileInput, 'files', {
      value: [makePngFile('node-metrics.png')],
      configurable: true,
    })
    fileInput.dispatchEvent(new Event('change'))
    await new Promise((resolve) => setTimeout(resolve, 20))
    await flushPromises()

    const answeredTicket = makeTicket({ status: 'answered' })
    listTickets.mockResolvedValueOnce({
      items: [answeredTicket],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    replyTicket.mockResolvedValueOnce({
      ticket: answeredTicket,
      messages: [
        { id: 1, role: 'user', body: 'Seeing <b>502</b> error', created_at: '2026-12-01T08:00:00Z' },
        { id: 2, role: 'staff', body: 'Upstream node was recycled, please retry.', created_at: '2026-12-01T08:20:00Z' },
      ],
    })

    const textarea = wrapper.get('[data-testid="ticket-reply-input"] textarea')
    await textarea.setValue('Upstream node was recycled, please retry.')
    await wrapper.get('[data-testid="ticket-reply-submit-btn"]').trigger('click')
    await flushPromises()

    expect(replyTicket).toHaveBeenCalledWith(55, {
      body: 'Upstream node was recycled, please retry.',
      images: [expect.objectContaining({ name: 'node-metrics.png' })],
    })
    expect(wrapper.get('[data-testid="ticket-message-2"]').attributes('data-sender')).toBe('self')
    expect(wrapper.get('[data-testid="admin-ticket-status-55"]').text()).toContain('tickets.status.answered')

    // Admin close -> closed read-only
    const closedTicket = makeTicket({ status: 'closed' })
    listTickets.mockResolvedValueOnce({
      items: [closedTicket],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    closeTicket.mockResolvedValueOnce({
      ticket: closedTicket,
      messages: [
        { id: 1, role: 'user', body: 'Seeing <b>502</b> error', created_at: '2026-12-01T08:00:00Z' },
        { id: 2, role: 'staff', body: 'Upstream node was recycled, please retry.', created_at: '2026-12-01T08:20:00Z' },
      ],
    })

    await wrapper.get('[data-testid="ticket-close-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="ticket-confirm-close-btn"]').trigger('click')
    await flushPromises()

    expect(closeTicket).toHaveBeenCalledWith(55)
    expect(wrapper.get('[data-testid="admin-ticket-status-55"]').text()).toContain('tickets.status.closed')
    expect(wrapper.find('[data-testid="ticket-closed-notice"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="ticket-reply-composer"]').exists()).toBe(false)

    wrapper.unmount()
    expect(revokeSpy).toHaveBeenCalled()
  })

  it('filters tickets by status and polls open conversation every 4s without disrupting admin draft', async () => {
    vi.useFakeTimers()

    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="admin-tickets-status-filter"]').setValue('closed')
    await flushPromises()
    expect(listTickets).toHaveBeenLastCalledWith({ page: 1, page_size: 20, status: 'closed' })

    const openTicket = makeTicket({ id: 55, status: 'open', updated_at: '2026-12-01T08:00:00Z' })
    listTickets.mockResolvedValue({
      items: [openTicket],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    await wrapper.get('[data-testid="admin-tickets-status-filter"]').setValue('')
    await flushPromises()

    getTicket.mockResolvedValueOnce({
      ticket: openTicket,
      messages: [{ id: 1, role: 'user', body: 'Hello support', created_at: '2026-12-01T08:00:00Z' }],
    })
    await wrapper.get('[data-testid="admin-ticket-open-55"]').trigger('click')
    await flushPromises()

    const textarea = wrapper.get('[data-testid="ticket-reply-input"] textarea')
    await textarea.setValue('Working on your trace...')

    getTicket.mockResolvedValueOnce({
      ticket: makeTicket({ id: 55, status: 'open', updated_at: '2026-12-01T08:03:00Z' }),
      messages: [
        { id: 1, role: 'user', body: 'Hello support', created_at: '2026-12-01T08:00:00Z' },
        { id: 2, role: 'user', body: 'Added extra error line', created_at: '2026-12-01T08:03:00Z' },
      ],
    })
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()

    expect(wrapper.find('[data-testid="ticket-message-2"]').exists()).toBe(true)
    expect((textarea.element as HTMLTextAreaElement).value).toBe('Working on your trace...')

    // Leaving via back button stops polling
    await wrapper.get('[data-testid="ticket-chat-back-btn"]').trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(8000)
    expect(getTicket).toHaveBeenCalledTimes(2)
  })

  it('ignores stale list/detail responses, blocks actions until detail loads, and prevents duplicate close/reply', async () => {
    const deferred = <T,>() => {
      let resolve!: (value: T) => void
      let reject!: (reason?: unknown) => void
      const promise = new Promise<T>((res, rej) => {
        resolve = res
        reject = rej
      })
      return { promise, resolve, reject }
    }

    const ticketA = makeTicket({ id: 55, subject: 'Admin Ticket A', status: 'open' })
    const ticketB = makeTicket({ id: 56, subject: 'Admin Ticket B', status: 'open' })

    const list1 = deferred<{ items: SupportTicket[]; total: number; page: number; page_size: number; pages: number }>()
    const list2 = deferred<{ items: SupportTicket[]; total: number; page: number; page_size: number; pages: number }>()
    listTickets.mockReturnValueOnce(list1.promise).mockReturnValueOnce(list2.promise)

    const wrapper = mountView()
    await wrapper.get('[data-testid="admin-tickets-status-filter"]').setValue('open')

    list2.resolve({ items: [ticketA, ticketB], total: 2, page: 1, page_size: 20, pages: 1 })
    await flushPromises()
    list1.resolve({ items: [makeTicket({ id: 888, subject: 'Stale Admin Ticket' })], total: 1, page: 1, page_size: 20, pages: 1 })
    await flushPromises()

    expect(wrapper.find('[data-testid="admin-ticket-subject-888"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="admin-ticket-subject-55"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="admin-ticket-subject-56"]').exists()).toBe(true)

    // Open A -> switch to B -> A resolves late -> B must remain active
    const detailA = deferred<SupportTicketDetailResponse>()
    const detailB = deferred<SupportTicketDetailResponse>()
    getTicket.mockReturnValueOnce(detailA.promise).mockReturnValueOnce(detailB.promise)

    await wrapper.get('[data-testid="admin-ticket-open-55"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="ticket-reply-composer"]').exists()).toBe(false)

    await wrapper.get('[data-testid="admin-ticket-open-56"]').trigger('click')
    await flushPromises()
    detailB.resolve({
      ticket: ticketB,
      messages: [{ id: 2, role: 'user', body: 'Admin B body', created_at: '2026-12-01T08:05:00Z' }],
    })
    await flushPromises()

    detailA.resolve({
      ticket: ticketA,
      messages: [{ id: 1, role: 'user', body: 'Stale Admin A body', created_at: '2026-12-01T08:00:00Z' }],
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="ticket-detail-subject"]').text()).toContain('Admin Ticket B')
    expect(wrapper.get('[data-testid="ticket-message-body"]').text()).toBe('Admin B body')

    // Double-submit guard on close
    const workspace = wrapper.findComponent(TicketChatWorkspace)
    const closeDeferred = deferred<SupportTicketDetailResponse>()
    closeTicket.mockReturnValueOnce(closeDeferred.promise)

    workspace.vm.$emit('close-ticket')
    workspace.vm.$emit('close-ticket')
    await flushPromises()
    expect(closeTicket).toHaveBeenCalledTimes(1)
    expect(closeTicket).toHaveBeenCalledWith(56)

    closeDeferred.resolve({
      ticket: makeTicket({ id: 56, subject: 'Admin Ticket B', status: 'closed' }),
      messages: [{ id: 2, role: 'user', body: 'Admin B body', created_at: '2026-12-01T08:05:00Z' }],
    })
    await flushPromises()
  })
})
