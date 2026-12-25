import { beforeEach, describe, expect, it, vi } from 'vitest'
import { TICKET_LIMITS, adminTicketsAPI, userTicketsAPI } from '../supportTickets'
import {
  detectImageMimeFromBytes,
  extractClipboardImageFiles,
  validateTicketImageFile,
} from '@/utils/ticketImages'

const { apiGet, apiPost } = vi.hoisted(() => ({
  apiGet: vi.fn(),
  apiPost: vi.fn(),
}))

vi.mock('../client', () => ({
  apiClient: {
    get: apiGet,
    post: apiPost,
  },
}))

const PNG_BYTES = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00])
const JPEG_BYTES = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10])
const GIF_BYTES = new Uint8Array([0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00])
const WEBP_BYTES = new Uint8Array([
  0x52, 0x49, 0x46, 0x46, 0x24, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50, 0x56, 0x50,
])

describe('supportTickets API contract', () => {
  beforeEach(() => {
    apiGet.mockReset()
    apiPost.mockReset()
  })

  it('keeps JSON POST and preserves pasted whitespace when creating or replying without images', async () => {
    apiPost.mockResolvedValue({ data: { ticket: { id: 1 }, messages: [] } })

    await userTicketsAPI.create({
      subject: '  API timeout  ',
      body: '  504 on stream  ',
      request_id: '  req-1  ',
    })
    expect(apiPost).toHaveBeenNthCalledWith(1, '/support/tickets', {
      subject: 'API timeout',
      body: '  504 on stream  ',
      request_id: 'req-1',
    })

    const log = '  Follow up\n\tat stream.go:42\n'
    await userTicketsAPI.reply(1, log)
    expect(apiPost).toHaveBeenNthCalledWith(2, '/support/tickets/1/messages', {
      body: log,
    })

    await adminTicketsAPI.reply(1, { body: '  Checking now  ', images: [] })
    expect(apiPost).toHaveBeenNthCalledWith(3, '/admin/support/tickets/1/messages', {
      body: '  Checking now  ',
    })
  })

  it('sends routing consent without enabling diagnosis and forwards staff filters', async () => {
    apiPost.mockResolvedValue({ data: {} })
    apiGet.mockResolvedValue({ data: {} })
    const ticket = { subject: 'invoice', body: 'payment', use_routing: true }
    await userTicketsAPI.create(ticket)
    expect(apiPost).toHaveBeenCalledWith('/support/tickets', ticket)
    await userTicketsAPI.create({ ...ticket, images: [new File([PNG_BYTES], 'invoice.png')] })
    expect(apiPost.mock.calls[1][1].get('use_routing')).toBe('true')
    expect(apiPost.mock.calls[1][1].has('use_ai')).toBe(false)
    await adminTicketsAPI.list({ status: 'open', route: 'billing' })
    expect(apiGet).toHaveBeenCalledWith('/admin/support/tickets', {
      params: expect.objectContaining({ status: 'open', route: 'billing' }),
    })
  })

  it('sends AI opt-in on both JSON and multipart creates and uses scoped transfer paths', async () => {
    apiPost.mockResolvedValue({ data: {} })
    await userTicketsAPI.create({ subject: 'failure', body: 'error', use_ai: true })
    expect(apiPost).toHaveBeenCalledWith('/support/tickets', { subject: 'failure', body: 'error', use_ai: true })
    await userTicketsAPI.create({ subject: 'failure', body: 'error', use_ai: true, images: [new File([PNG_BYTES], 'issue.png')] })
    expect(apiPost.mock.calls[1][1].get('use_ai')).toBe('true')
    await userTicketsAPI.handoff(5)
    expect(apiPost).toHaveBeenCalledWith('/support/tickets/5/handoff', {})
    await adminTicketsAPI.handoff(5)
    expect(apiPost).toHaveBeenCalledWith('/admin/support/tickets/5/handoff', {})
  })

  it('sends multipart/form-data without boundary-less Content-Type header when images are attached', async () => {
    apiPost.mockResolvedValue({ data: { ticket: { id: 2 }, messages: [] } })

    const img1 = new File([PNG_BYTES], 'err1.png', { type: 'image/png' })
    const img2 = new File([JPEG_BYTES], 'err2.jpg', { type: 'image/jpeg' })

    await userTicketsAPI.create({
      subject: '  Screenshot report  ',
      body: '  \n  ',
      request_id: '  req-2  ',
      images: [img1, img2],
    })

    const [createUrl, createForm, createConfig] = apiPost.mock.calls[0]
    expect(createUrl).toBe('/support/tickets')
    expect(createForm).toBeInstanceOf(FormData)
    expect(createForm.get('subject')).toBe('Screenshot report')
    expect(createForm.get('body')).toBeNull()
    expect(createForm.get('request_id')).toBe('req-2')
    expect(createForm.getAll('images')).toHaveLength(2)
    expect(createConfig).toEqual({ headers: { 'Content-Type': false } })

    const rawMultipartBody = '  See attached\n\tat main.ts:9\n'
    await userTicketsAPI.reply(2, { body: rawMultipartBody, images: [img1] })
    const [replyUrl, replyForm, replyConfig] = apiPost.mock.calls[1]
    expect(replyUrl).toBe('/support/tickets/2/messages')
    expect(replyForm).toBeInstanceOf(FormData)
    expect(replyForm.get('body')).toBe(rawMultipartBody)
    expect(replyForm.getAll('images')).toHaveLength(1)
    expect(replyConfig).toEqual({ headers: { 'Content-Type': false } })

    await adminTicketsAPI.reply(2, { body: '   ', images: [img2] })
    const [adminReplyUrl, adminReplyForm, adminReplyConfig] = apiPost.mock.calls[2]
    expect(adminReplyUrl).toBe('/admin/support/tickets/2/messages')
    expect(adminReplyForm).toBeInstanceOf(FormData)
    expect(adminReplyForm.get('body')).toBeNull()
    expect(adminReplyForm.getAll('images')).toHaveLength(1)
    expect(adminReplyConfig).toEqual({ headers: { 'Content-Type': false } })
  })

  it('fetches ticket attachments as authenticated Blobs through apiClient without query tokens', async () => {
    const fakeBlob = new Blob([PNG_BYTES], { type: 'image/png' })
    apiGet.mockResolvedValue({ data: fakeBlob })
    const controller = new AbortController()

    const userBlob = await userTicketsAPI.getAttachment(10, 99, controller.signal)
    expect(userBlob).toBe(fakeBlob)
    expect(apiGet).toHaveBeenNthCalledWith(1, '/support/tickets/10/attachments/99', {
      responseType: 'blob',
      signal: controller.signal,
    })

    const adminBlob = await adminTicketsAPI.getAttachment(10, 99, controller.signal)
    expect(adminBlob).toBe(fakeBlob)
    expect(apiGet).toHaveBeenNthCalledWith(2, '/admin/support/tickets/10/attachments/99', {
      responseType: 'blob',
      signal: controller.signal,
    })
  })
})

describe('ticketImages byte validation and clipboard helpers', () => {
  it('validates PNG, JPEG, GIF, and WebP by file magic bytes and rejects spoofed or oversized files', async () => {
    expect(detectImageMimeFromBytes(PNG_BYTES)).toBe('image/png')
    expect(detectImageMimeFromBytes(JPEG_BYTES)).toBe('image/jpeg')
    expect(detectImageMimeFromBytes(GIF_BYTES)).toBe('image/gif')
    expect(detectImageMimeFromBytes(WEBP_BYTES)).toBe('image/webp')
    expect(detectImageMimeFromBytes(new TextEncoder().encode('<svg></svg>'))).toBeNull()

    const validPng = new File([PNG_BYTES], 'valid.png', { type: 'image/png' })
    expect(await validateTicketImageFile(validPng)).toEqual({ ok: true, detectedType: 'image/png' })

    const spoofedPng = new File(['<html>not an image</html>'], 'spoof.png', { type: 'image/png' })
    expect(await validateTicketImageFile(spoofedPng)).toEqual({ ok: false, reason: 'unsupportedType' })

    const emptyFile = new File([], 'empty.png', { type: 'image/png' })
    expect(await validateTicketImageFile(emptyFile)).toEqual({ ok: false, reason: 'empty' })

    const oversized = new File([new Uint8Array(TICKET_LIMITS.maxImageBytes + 1)], 'huge.png', {
      type: 'image/png',
    })
    expect(await validateTicketImageFile(oversized)).toEqual({ ok: false, reason: 'tooLarge' })
  })

  it('extracts image files from clipboardData items and files', () => {
    const pasted = new File([PNG_BYTES], 'clip.png', { type: 'image/png' })
    const fakeDataTransfer = {
      items: [
        { kind: 'string', type: 'text/plain', getAsFile: () => null },
        { kind: 'file', type: 'image/png', getAsFile: () => pasted },
      ],
      files: [],
    } as unknown as DataTransfer

    expect(extractClipboardImageFiles(fakeDataTransfer)).toEqual([pasted])
  })
})
