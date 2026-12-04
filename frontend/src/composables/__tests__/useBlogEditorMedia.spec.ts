import { effectScope, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  adminImage: vi.fn(),
}))

vi.mock('@/api/blog', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/blog')>()),
  blogAPI: {
    adminImage: mocks.adminImage,
  },
}))

import { DEFAULT_BLOG_COVER } from '@/api/blog'
import {
  MAX_BLOG_IMAGE_BYTES,
  deriveBlogImageAlt,
  extractClipboardImageFiles,
  extractDroppedFiles,
  formatBlogImageMarkdown,
  hasDraggedFiles,
  rebaseTextRange,
  resolveBlogImageUploadErrorKey,
  useBlogCoverPreview,
  validateBlogImageFile,
} from '../useBlogEditorMedia'

const UUID_1 = '11111111-1111-4111-8111-111111111111'
const UUID_2 = '22222222-2222-4222-8222-222222222222'

function makeFile(name: string, type: string, size = 128): File {
  return new File([new Uint8Array(size)], name, { type })
}

describe('useBlogEditorMedia helpers', () => {
  it('validates allowed image types and 5 MiB size limit', () => {
    expect(validateBlogImageFile(makeFile('a.png', 'image/png', 100))).toEqual({ ok: true })
    expect(validateBlogImageFile(makeFile('a.jpg', 'image/jpeg', MAX_BLOG_IMAGE_BYTES))).toEqual({
      ok: true,
    })
    expect(validateBlogImageFile(makeFile('a.webp', 'image/webp', 100))).toEqual({ ok: true })
    expect(validateBlogImageFile(makeFile('a.gif', 'image/gif', 100))).toEqual({ ok: true })
    expect(validateBlogImageFile(makeFile('a.webp', '', 100))).toEqual({ ok: true })

    expect(validateBlogImageFile(makeFile('empty.png', 'image/png', 0))).toEqual({
      ok: false,
      reason: 'empty',
    })
    expect(
      validateBlogImageFile(makeFile('huge.png', 'image/png', MAX_BLOG_IMAGE_BYTES + 1))
    ).toEqual({
      ok: false,
      reason: 'tooLarge',
    })
    expect(validateBlogImageFile(makeFile('vector.svg', 'image/svg+xml', 100))).toEqual({
      ok: false,
      reason: 'unsupportedType',
    })
    expect(validateBlogImageFile(makeFile('doc.pdf', 'application/pdf', 100))).toEqual({
      ok: false,
      reason: 'unsupportedType',
    })
    expect(validateBlogImageFile(makeFile('unknown.bin', '', 100))).toEqual({
      ok: false,
      reason: 'unsupportedType',
    })
  })

  it('extracts clipboard image files while ignoring plain text paste', () => {
    const img1 = makeFile('shot1.png', 'image/png')
    const img2 = makeFile('shot2.webp', 'image/webp')
    const pdf = makeFile('spec.pdf', 'application/pdf')

    const textOnly = {
      items: [{ kind: 'string', type: 'text/plain', getAsFile: () => null }],
      files: [],
    } as unknown as DataTransfer
    expect(extractClipboardImageFiles(textOnly)).toEqual([])

    const mixedClipboard = {
      items: [
        { kind: 'string', type: 'text/plain', getAsFile: () => null },
        { kind: 'file', type: 'image/png', getAsFile: () => img1 },
        { kind: 'file', type: 'application/pdf', getAsFile: () => pdf },
        { kind: 'file', type: 'image/webp', getAsFile: () => img2 },
      ],
      files: [img1, pdf, img2],
    } as unknown as DataTransfer
    expect(extractClipboardImageFiles(mixedClipboard)).toEqual([img1, img2])

    const filesFallback = {
      items: [],
      files: [img1],
    } as unknown as DataTransfer
    expect(extractClipboardImageFiles(filesFallback)).toEqual([img1])
  })

  it('detects dragged files separately from dragged text and extracts dropped files', () => {
    const textDrag = { types: ['text/plain'], files: [] } as unknown as DataTransfer
    expect(hasDraggedFiles(textDrag)).toBe(false)

    const img = makeFile('drop.png', 'image/png')
    const fileDrag = { types: ['Files'], files: [img] } as unknown as DataTransfer
    expect(hasDraggedFiles(fileDrag)).toBe(true)
    expect(extractDroppedFiles(fileDrag)).toEqual([img])
  })

  it('derives accessible image alt text and falls back for generic names', () => {
    expect(deriveBlogImageAlt('release-architecture_v2.png', 'Blog image')).toBe(
      'release architecture v2'
    )
    expect(deriveBlogImageAlt('[hero](1).webp', 'Blog image')).toBe('hero 1')
    expect(deriveBlogImageAlt('image.png', 'Blog image')).toBe('Blog image')
    expect(deriveBlogImageAlt('clipboard.png', 'Blog image')).toBe('Blog image')
    expect(deriveBlogImageAlt('', 'Blog image')).toBe('Blog image')
  })

  it('formats single and multiple Markdown image blocks with clean spacing', () => {
    const images = [
      { alt: 'First', path: `/api/v1/blog/images/${UUID_1}` },
      { alt: 'Second', path: `/api/v1/blog/images/${UUID_2}` },
    ]
    expect(formatBlogImageMarkdown(images, '', '')).toBe(
      `![First](/api/v1/blog/images/${UUID_1})\n\n![Second](/api/v1/blog/images/${UUID_2})\n`
    )
    expect(formatBlogImageMarkdown([images[0]], 'Hello', 'world')).toBe(
      `\n\n![First](/api/v1/blog/images/${UUID_1})\n\n`
    )
    expect(formatBlogImageMarkdown([images[0]], 'Hello\n\n', '\n\nworld')).toBe(
      `![First](/api/v1/blog/images/${UUID_1})`
    )
  })

  it('rebases selection ranges accurately across concurrent edits', () => {
    // Prefix insertion shifts caret forward
    expect(rebaseTextRange({ start: 5, end: 5 }, 'Hello world', 'Prefix: Hello world')).toEqual({
      start: 13,
      end: 13,
    })

    // Suffix insertion leaves caret unchanged
    expect(rebaseTextRange({ start: 5, end: 5 }, 'Hello world', 'Hello world!')).toEqual({
      start: 5,
      end: 5,
    })

    // Deletion before caret shifts caret backward
    expect(rebaseTextRange({ start: 10, end: 10 }, '0123456789abc', '56789abc')).toEqual({
      start: 5,
      end: 5,
    })

    // Edit overlapping a selection collapses safely after concurrent user edit instead of overwriting it
    expect(rebaseTextRange({ start: 6, end: 11 }, 'Hello world', 'Hello Sub2API')).toEqual({
      start: 13,
      end: 13,
    })
  })

  it('maps upload errors to localized keys', () => {
    expect(resolveBlogImageUploadErrorKey({ status: 413 })).toBe('blog.media.imageTooLarge')
    expect(resolveBlogImageUploadErrorKey({ status: 400, reason: 'BLOG_INVALID' })).toBe(
      'blog.media.invalidImage'
    )
    expect(resolveBlogImageUploadErrorKey({ status: 404, reason: 'BLOG_NOT_FOUND' })).toBe(
      'blog.notFoundError'
    )
    expect(resolveBlogImageUploadErrorKey({ status: 409, reason: 'BLOG_CONFLICT' })).toBe(
      'blog.conflictError'
    )
    expect(resolveBlogImageUploadErrorKey(new Error('network'))).toBe('blog.media.uploadFailed')
  })
})

describe('useBlogCoverPreview', () => {
  const createObjectURL = vi.fn()
  const revokeObjectURL = vi.fn()
  const originalCreate = URL.createObjectURL
  const originalRevoke = URL.revokeObjectURL

  beforeEach(() => {
    vi.clearAllMocks()
    let counter = 0
    createObjectURL.mockImplementation(() => `blob:cover-${++counter}`)
    URL.createObjectURL = createObjectURL
    URL.revokeObjectURL = revokeObjectURL
  })

  afterEach(() => {
    URL.createObjectURL = originalCreate
    URL.revokeObjectURL = originalRevoke
  })

  it('uses default cover when absent, fetches authenticated blob when custom, and revokes on change/remove/dispose', async () => {
    const postId = ref(7)
    const coverPath = ref<string | undefined>('')

    const scope = effectScope()
    const state = scope.run(() =>
      useBlogCoverPreview(
        () => postId.value,
        () => coverPath.value
      )
    )!

    await nextTick()
    expect(state.previewUrl.value).toBe(DEFAULT_BLOG_COVER)
    expect(state.isCustomCover.value).toBe(false)
    expect(mocks.adminImage).not.toHaveBeenCalled()

    // Set custom unpublished cover
    mocks.adminImage.mockResolvedValueOnce(new Blob(['img-1'], { type: 'image/png' }))
    coverPath.value = `/api/v1/blog/images/${UUID_1}`
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(mocks.adminImage).toHaveBeenCalledWith(7, UUID_1, expect.any(AbortSignal))
    expect(state.previewUrl.value).toBe('blob:cover-1')
    expect(state.isCustomCover.value).toBe(true)
    expect(state.loadFailed.value).toBe(false)

    // Replace custom cover -> revokes blob:cover-1 and fetches UUID_2
    mocks.adminImage.mockResolvedValueOnce(new Blob(['img-2'], { type: 'image/webp' }))
    coverPath.value = `/api/v1/blog/images/${UUID_2}`
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(revokeObjectURL).toHaveBeenCalledWith('blob:cover-1')
    expect(mocks.adminImage).toHaveBeenCalledWith(7, UUID_2, expect.any(AbortSignal))
    expect(state.previewUrl.value).toBe('blob:cover-2')

    // Remove cover -> revokes blob:cover-2 and reverts to default cover
    coverPath.value = ''
    await nextTick()

    expect(revokeObjectURL).toHaveBeenCalledWith('blob:cover-2')
    expect(state.previewUrl.value).toBe(DEFAULT_BLOG_COVER)
    expect(state.isCustomCover.value).toBe(false)

    // Re-add cover then dispose scope -> revokes on unmount
    mocks.adminImage.mockResolvedValueOnce(new Blob(['img-3'], { type: 'image/png' }))
    coverPath.value = `/api/v1/blog/images/${UUID_1}`
    await nextTick()
    await Promise.resolve()
    await nextTick()
    expect(state.previewUrl.value).toBe('blob:cover-3')

    scope.stop()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:cover-3')
  })

  it('handles cover preview load failure and supports retry', async () => {
    const postId = ref(9)
    const coverPath = ref(`/api/v1/blog/images/${UUID_1}`)

    mocks.adminImage.mockRejectedValueOnce(new Error('load failed'))

    const scope = effectScope()
    const state = scope.run(() =>
      useBlogCoverPreview(
        () => postId.value,
        () => coverPath.value
      )
    )!

    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(state.loadFailed.value).toBe(true)
    expect(state.previewUrl.value).toBe('')

    mocks.adminImage.mockResolvedValueOnce(new Blob(['ok'], { type: 'image/png' }))
    state.retry()
    await nextTick()
    await Promise.resolve()
    await nextTick()

    expect(state.loadFailed.value).toBe(false)
    expect(state.previewUrl.value).toBe('blob:cover-1')

    scope.stop()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:cover-1')
  })
})
