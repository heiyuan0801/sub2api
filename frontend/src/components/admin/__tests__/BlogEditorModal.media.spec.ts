import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  adminPost: vi.fn(),
  savePost: vi.fn(),
  setPublished: vi.fn(),
  uploadImage: vi.fn(),
  adminImage: vi.fn(),
  translations: vi.fn(),
  queueTranslations: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/blog', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api/blog')>()),
  blogAPI: {
    adminPost: mocks.adminPost,
    savePost: mocks.savePost,
    setPublished: mocks.setPublished,
    uploadImage: mocks.uploadImage,
    adminImage: mocks.adminImage,
    translations: mocks.translations,
    queueTranslations: mocks.queueTranslations,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess: mocks.showSuccess,
    showError: mocks.showError,
  }),
}))

vi.mock('vue-router', () => ({
  RouterLink: {
    props: ['to'],
    template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
  },
  useRoute: () => ({ path: '/admin/blog', query: {}, hash: '' }),
  useRouter: () => ({ push: vi.fn(), resolve: vi.fn(() => ({ href: '' })) }),
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      `${key}${params ? ` ${Object.entries(params).map(([k, v]) => `${k}=${v}`).join(' ')}` : ''}`,
  }),
}))

import { DEFAULT_BLOG_COVER, type BlogPost } from '@/api/blog'
import { MAX_BLOG_IMAGE_BYTES } from '@/composables/useBlogEditorMedia'
import BlogEditorModal from '../BlogEditorModal.vue'

const UUID_1 = '11111111-1111-4111-8111-111111111111'
const UUID_2 = '22222222-2222-4222-8222-222222222222'
const UUID_3 = '33333333-3333-4333-8333-333333333333'

const baseDialogStub = {
  props: ['show', 'title', 'closeOnEscape', 'showCloseButton'],
  emits: ['close'],
  template: `
    <div
      v-if="show"
      data-testid="dialog-stub"
      :data-close-on-escape="String(closeOnEscape)"
      :data-show-close-button="String(showCloseButton)"
    >
      <header>{{ title }}</header>
      <button type="button" data-testid="dialog-close-btn" @click="$emit('close')">x</button>
      <slot />
      <div data-testid="dialog-footer"><slot name="footer" /></div>
    </div>
  `,
}

function makeFile(name: string, type = 'image/png', size = 128): File {
  return new File([new Uint8Array(size)], name, { type })
}

function selectFilesOnInput(inputEl: HTMLInputElement, files: File[]) {
  Object.defineProperty(inputEl, 'files', {
    value: files,
    configurable: true,
  })
  inputEl.dispatchEvent(new Event('change', { bubbles: true }))
}

function createDeferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe('BlogEditorModal media & cover support', () => {
  const createObjectURL = vi.fn()
  const revokeObjectURL = vi.fn()
  const originalCreate = URL.createObjectURL
  const originalRevoke = URL.revokeObjectURL

  beforeEach(() => {
    vi.clearAllMocks()
    mocks.translations.mockResolvedValue([])
    let counter = 0
    createObjectURL.mockImplementation(() => `blob:test-${++counter}`)
    URL.createObjectURL = createObjectURL
    URL.revokeObjectURL = revokeObjectURL
  })

  afterEach(() => {
    URL.createObjectURL = originalCreate
    URL.revokeObjectURL = originalRevoke
  })

  function mountEditor(post?: BlogPost) {
    return mount(BlogEditorModal, {
      props: post ? { post } : undefined,
      global: {
        stubs: { BaseDialog: baseDialogStub },
      },
    })
  }

  it('saves the source before queueing all other languages without publishing the article', async () => {
    const draft: BlogPost = {
      id: 8, revision: 2, status: 'draft', published_revision: 0, updated_at: '',
      slug: 'first-request', title: 'First request', description: 'Intro', markdown: 'Open a terminal.',
    }
    mocks.savePost.mockResolvedValueOnce({ ...draft, revision: 3, locale: 'en' })
    mocks.queueTranslations.mockResolvedValueOnce([])
    const wrapper = mountEditor(draft)
    await wrapper.get('[data-testid="blog-queue-translations"]').trigger('click')
    await flushPromises()
    expect(mocks.savePost).toHaveBeenCalledWith(expect.objectContaining({ locale: 'en', revision: 2 }), 8)
    expect(mocks.queueTranslations).toHaveBeenCalledWith(8, 3, ['zh', 'zh-TW', 'ja', 'ko', 'es', 'fr', 'de', 'pt-BR'])
    expect(mocks.setPublished).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('renders default cover for old posts without cover_image and preserves revision on save', async () => {
    const oldPost: BlogPost = {
      id: 4,
      slug: 'legacy-post',
      title: 'Legacy Post',
      description: 'Old post without cover field',
      markdown: 'Legacy body text',
      revision: 6,
      status: 'published',
      published_revision: 6,
      published_slug: 'legacy-post',
      updated_at: '2026-12-01T00:00:00Z',
    }

    const wrapper = mountEditor(oldPost)
    await flushPromises()

    const img = wrapper.get('[data-testid="blog-editor-cover-image"]')
    expect(img.attributes('src')).toBe(DEFAULT_BLOG_COVER)
    expect(img.attributes('alt')).toContain('blog.media.defaultCoverAlt')
    expect(wrapper.find('[data-testid="blog-editor-cover-remove"]').exists()).toBe(false)
    expect(mocks.adminImage).not.toHaveBeenCalled()

    // Editing title and saving keeps revision 6 and sends empty cover_image
    await wrapper.get('[data-testid="blog-editor-title"] input').setValue('Legacy Post Updated')
    mocks.savePost.mockResolvedValueOnce({ ...oldPost, title: 'Legacy Post Updated', revision: 7, cover_image: '' })

    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(mocks.savePost).toHaveBeenCalledWith(
      {
        slug: 'legacy-post',
        title: 'Legacy Post Updated',
        description: 'Old post without cover field',
        markdown: 'Legacy body text',
        revision: 6,
        cover_image: '',
      },
      4
    )
    wrapper.unmount()
  })

  it('previews unpublished cover via authenticated Blob, replaces and removes cover, revokes URLs, and saves empty string to clear', async () => {
    const draftPost: BlogPost = {
      id: 11,
      cover_image: `/api/v1/blog/images/${UUID_1}`,
      slug: 'draft-with-cover',
      title: 'Draft With Cover',
      description: 'Summary',
      markdown: 'Body',
      revision: 2,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-03T10:00:00Z',
    }

    mocks.adminImage.mockResolvedValueOnce(new Blob(['cover-1'], { type: 'image/png' }))

    const wrapper = mountEditor(draftPost)
    await flushPromises()

    // Unpublished cover preview uses authenticated blob
    expect(mocks.adminImage).toHaveBeenCalledWith(11, UUID_1, expect.any(AbortSignal))
    expect(wrapper.get('[data-testid="blog-editor-cover-image"]').attributes('src')).toBe('blob:test-1')
    expect(wrapper.find('[data-testid="blog-editor-cover-remove"]').exists()).toBe(true)

    // Replace cover -> uploads without auto-saving/publishing, revokes old blob, loads new blob
    mocks.uploadImage.mockResolvedValueOnce(`/api/v1/blog/images/${UUID_2}`)
    mocks.adminImage.mockResolvedValueOnce(new Blob(['cover-2'], { type: 'image/webp' }))

    const coverInput = wrapper.get('[data-testid="blog-editor-cover-input"]').element as HTMLInputElement
    selectFilesOnInput(coverInput, [makeFile('hero.webp', 'image/webp')])
    await flushPromises()

    expect(mocks.uploadImage).toHaveBeenCalledWith(11, expect.any(File))
    expect(mocks.savePost).not.toHaveBeenCalled()
    expect(mocks.setPublished).not.toHaveBeenCalled()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test-1')
    expect(mocks.adminImage).toHaveBeenCalledWith(11, UUID_2, expect.any(AbortSignal))
    expect(wrapper.get('[data-testid="blog-editor-cover-image"]').attributes('src')).toBe('blob:test-2')
    expect(wrapper.text()).toContain('blog.unsaved')

    // Remove cover -> reverts to default cover, revokes blob:test-2, marks dirty
    await wrapper.get('[data-testid="blog-editor-cover-remove"]').trigger('click')
    await flushPromises()

    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test-2')
    expect(wrapper.get('[data-testid="blog-editor-cover-image"]').attributes('src')).toBe(DEFAULT_BLOG_COVER)
    expect(wrapper.find('[data-testid="blog-editor-cover-remove"]').exists()).toBe(false)

    // Save draft sends canonical empty string to clear cover_image
    mocks.savePost.mockResolvedValueOnce({ ...draftPost, cover_image: '', revision: 3 })
    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(mocks.savePost).toHaveBeenCalledWith(
      expect.objectContaining({
        cover_image: '',
        revision: 2,
      }),
      11
    )

    wrapper.unmount()
  })

  it('requires valid title and slug for first upload on brand-new article, then auto-saves draft without publishing', async () => {
    const wrapper = mountEditor()
    await flushPromises()

    // Fill only markdown (no title/slug) -> attempting cover upload shows clear localized message
    await wrapper.get('[data-testid="blog-editor-markdown"]').setValue('Work in progress')
    const coverInput = wrapper.get('[data-testid="blog-editor-cover-input"]').element as HTMLInputElement
    selectFilesOnInput(coverInput, [makeFile('cover.png', 'image/png')])
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-alert"]').text()).toContain(
      'blog.media.titleSlugRequiredForUpload'
    )
    expect(mocks.savePost).not.toHaveBeenCalled()
    expect(mocks.uploadImage).not.toHaveBeenCalled()
    // User edits preserved
    expect((wrapper.get('[data-testid="blog-editor-markdown"]').element as HTMLTextAreaElement).value).toBe(
      'Work in progress'
    )

    // Provide valid title & slug -> first upload saves draft automatically (not published), then uploads cover
    await wrapper.get('[data-testid="blog-editor-title"] input').setValue('Brand New Post')
    await wrapper.get('[data-testid="blog-editor-slug"] input').setValue('brand-new-post')

    const createdDraft: BlogPost = {
      id: 33,
      cover_image: '',
      slug: 'brand-new-post',
      title: 'Brand New Post',
      description: '',
      markdown: 'Work in progress',
      revision: 1,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-04T10:00:00Z',
    }
    mocks.savePost.mockResolvedValueOnce(createdDraft)
    mocks.uploadImage.mockResolvedValueOnce(`/api/v1/blog/images/${UUID_1}`)
    mocks.adminImage.mockResolvedValueOnce(new Blob(['new-cover'], { type: 'image/png' }))

    selectFilesOnInput(coverInput, [makeFile('cover.png', 'image/png')])
    await flushPromises()

    expect(mocks.savePost).toHaveBeenCalledTimes(1)
    expect(mocks.setPublished).not.toHaveBeenCalled()
    expect(mocks.uploadImage).toHaveBeenCalledWith(33, expect.any(File))
    expect(wrapper.emitted('changed')?.[0]).toEqual([createdDraft])
    expect(wrapper.get('[data-testid="blog-editor-cover-image"]').attributes('src')).toBe('blob:test-1')
    // Cover was uploaded after draft creation -> unsaved until user saves draft
    expect(wrapper.text()).toContain('blog.unsaved')

    // Explicitly saving persists canonical cover URL (never blob URL)
    mocks.savePost.mockResolvedValueOnce({
      ...createdDraft,
      cover_image: `/api/v1/blog/images/${UUID_1}`,
      revision: 2,
    })
    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(mocks.savePost).toHaveBeenLastCalledWith(
      expect.objectContaining({
        cover_image: `/api/v1/blog/images/${UUID_1}`,
        revision: 1,
      }),
      33
    )

    wrapper.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test-1')
  })

  it('inserts multiple inline images at cursor via picker, renders unpublished markdown preview via adminImage, and never puts blob URL in Markdown', async () => {
    const post: BlogPost = {
      id: 15,
      cover_image: '',
      slug: 'inline-images',
      title: 'Inline Images',
      description: '',
      markdown: 'Intro paragraph.\n\nOutro paragraph.',
      revision: 4,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-04T10:00:00Z',
    }

    const wrapper = mountEditor(post)
    await flushPromises()

    const textarea = wrapper.get('[data-testid="blog-editor-markdown"]').element as HTMLTextAreaElement
    textarea.focus()
    textarea.setSelectionRange(16, 16) // Right after "Intro paragraph."
    await wrapper.get('[data-testid="blog-editor-markdown"]').trigger('select')

    mocks.uploadImage
      .mockResolvedValueOnce(`/api/v1/blog/images/${UUID_1}`)
      .mockResolvedValueOnce(`/api/v1/blog/images/${UUID_2}`)
    mocks.adminImage
      .mockResolvedValueOnce(new Blob(['img-a'], { type: 'image/png' }))
      .mockResolvedValueOnce(new Blob(['img-b'], { type: 'image/jpeg' }))

    const fileInput = wrapper.get('[data-testid="blog-editor-image-input"]').element as HTMLInputElement
    selectFilesOnInput(fileInput, [
      makeFile('system-architecture.png', 'image/png'),
      makeFile('benchmark_chart.jpg', 'image/jpeg'),
    ])
    await flushPromises()

    expect(mocks.savePost).not.toHaveBeenCalled()
    expect(mocks.setPublished).not.toHaveBeenCalled()

    const value = textarea.value
    expect(value).toContain(`![system architecture](/api/v1/blog/images/${UUID_1})`)
    expect(value).toContain(`![benchmark chart](/api/v1/blog/images/${UUID_2})`)
    expect(value).not.toContain('blob:')
    expect(value.indexOf(UUID_1)).toBeLessThan(value.indexOf(UUID_2))
    expect(value.indexOf('Intro paragraph.')).toBeLessThan(value.indexOf(UUID_1))
    expect(value.indexOf(UUID_2)).toBeLessThan(value.indexOf('Outro paragraph.'))

    // Preview fetches unpublished blog images via authenticated adminImage endpoint
    expect(mocks.adminImage).toHaveBeenCalledWith(15, UUID_1, expect.any(AbortSignal))
    expect(mocks.adminImage).toHaveBeenCalledWith(15, UUID_2, expect.any(AbortSignal))

    const previewImgs = wrapper.findAll('[data-testid="blog-editor-preview"] img')
    expect(previewImgs).toHaveLength(2)
    expect(previewImgs[0].attributes('src')).toMatch(/^blob:test-/)
    expect(previewImgs[1].attributes('src')).toMatch(/^blob:test-/)

    wrapper.unmount()
  })

  it('supports clipboard image paste and drag/drop while preserving plain text clipboard paste', async () => {
    const post: BlogPost = {
      id: 18,
      cover_image: '',
      slug: 'paste-and-drop',
      title: 'Paste and Drop',
      description: '',
      markdown: 'Start End',
      revision: 1,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-04T10:00:00Z',
    }

    const wrapper = mountEditor(post)
    await flushPromises()

    const textareaWrapper = wrapper.get('[data-testid="blog-editor-markdown"]')
    const textarea = textareaWrapper.element as HTMLTextAreaElement
    textarea.focus()
    textarea.setSelectionRange(5, 5) // Between "Start" and " End"

    // 1. Plain text paste MUST NOT call preventDefault or trigger upload
    const textPasteEvent = new Event('paste', { bubbles: true, cancelable: true }) as ClipboardEvent
    Object.defineProperty(textPasteEvent, 'clipboardData', {
      value: {
        items: [{ kind: 'string', type: 'text/plain', getAsFile: () => null }],
        files: [],
      },
    })
    textarea.dispatchEvent(textPasteEvent)
    await flushPromises()

    expect(textPasteEvent.defaultPrevented).toBe(false)
    expect(mocks.uploadImage).not.toHaveBeenCalled()

    // 2. Clipboard image paste intercepts and inserts at caret
    mocks.uploadImage.mockResolvedValueOnce(`/api/v1/blog/images/${UUID_1}`)
    mocks.adminImage.mockResolvedValue(new Blob(['pasted'], { type: 'image/png' }))

    const pastedFile = makeFile('clipboard.png', 'image/png')
    const imagePasteEvent = new Event('paste', { bubbles: true, cancelable: true }) as ClipboardEvent
    Object.defineProperty(imagePasteEvent, 'clipboardData', {
      value: {
        items: [{ kind: 'file', type: 'image/png', getAsFile: () => pastedFile }],
        files: [pastedFile],
      },
    })
    textarea.dispatchEvent(imagePasteEvent)
    await flushPromises()

    expect(imagePasteEvent.defaultPrevented).toBe(true)
    expect(mocks.uploadImage).toHaveBeenCalledWith(18, pastedFile)
    expect(textarea.value).toContain(`![blog.media.defaultImageAlt](/api/v1/blog/images/${UUID_1})`)
    expect(textarea.value.indexOf('Start')).toBeLessThan(textarea.value.indexOf(UUID_1))
    expect(textarea.value.indexOf(UUID_1)).toBeLessThan(textarea.value.indexOf('End'))

    // 3. Drag & drop multiple files onto Markdown dropzone
    mocks.uploadImage
      .mockResolvedValueOnce(`/api/v1/blog/images/${UUID_2}`)
      .mockResolvedValueOnce(`/api/v1/blog/images/${UUID_3}`)

    const dropzone = wrapper.get('[data-testid="blog-editor-markdown-dropzone"]').element
    const dropFiles = [makeFile('diagram-1.png', 'image/png'), makeFile('diagram-2.gif', 'image/gif')]
    const dropEvent = new Event('drop', { bubbles: true, cancelable: true }) as DragEvent
    Object.defineProperty(dropEvent, 'dataTransfer', {
      value: {
        types: ['Files'],
        files: dropFiles,
      },
    })
    dropzone.dispatchEvent(dropEvent)
    await flushPromises()

    expect(dropEvent.defaultPrevented).toBe(true)
    expect(textarea.value).toContain(`![diagram 1](/api/v1/blog/images/${UUID_2})`)
    expect(textarea.value).toContain(`![diagram 2](/api/v1/blog/images/${UUID_3})`)

    wrapper.unmount()
  })

  it('disables conflicting save/publish/close during upload and rebases caret across concurrent typing without losing edits', async () => {
    const post: BlogPost = {
      id: 21,
      cover_image: '',
      slug: 'concurrent-edit',
      title: 'Concurrent Edit',
      description: '',
      markdown: 'Hello world',
      revision: 3,
      status: 'published',
      published_revision: 3,
      published_slug: 'concurrent-edit',
      updated_at: '2026-12-04T10:00:00Z',
    }

    const wrapper = mountEditor(post)
    await flushPromises()

    const textareaWrapper = wrapper.get('[data-testid="blog-editor-markdown"]')
    const textarea = textareaWrapper.element as HTMLTextAreaElement
    textarea.focus()
    textarea.setSelectionRange(5, 5) // "Hello| world"
    await textareaWrapper.trigger('select')

    const pendingUpload = createDeferred<string>()
    mocks.uploadImage.mockReturnValueOnce(pendingUpload.promise)
    mocks.adminImage.mockResolvedValueOnce(new Blob(['img'], { type: 'image/png' }))

    const fileInput = wrapper.get('[data-testid="blog-editor-image-input"]').element as HTMLInputElement
    selectFilesOnInput(fileInput, [makeFile('live-shot.png', 'image/png')])
    await flushPromises()

    // While upload is in flight: conflicting actions and closing are disabled
    expect(wrapper.find('[data-testid="blog-editor-inline-uploading"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="blog-editor-save-draft"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="blog-editor-publish"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="blog-editor-withdraw"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="dialog-stub"]').attributes('data-close-on-escape')).toBe('false')
    expect(wrapper.get('[data-testid="dialog-stub"]').attributes('data-show-close-button')).toBe('false')

    // Attempting to close while uploading is blocked
    await wrapper.get('[data-testid="dialog-close-btn"]').trigger('click')
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wrapper.find('[data-testid="blog-editor-confirm-discard"]').exists()).toBe(false)

    // User concurrently types a prefix BEFORE the original caret while upload is still pending
    await textareaWrapper.setValue('Intro: Hello world')

    // Now upload resolves -> must rebase caret from 5 to 12 ("Intro: Hello| world") and keep "Intro: "
    pendingUpload.resolve(`/api/v1/blog/images/${UUID_1}`)
    await flushPromises()

    expect(textarea.value).toBe(`Intro: Hello\n\n![live shot](/api/v1/blog/images/${UUID_1})\n\n world`)
    // Conflicting controls re-enabled once upload finishes
    expect(wrapper.get('[data-testid="blog-editor-save-draft"]').attributes('disabled')).toBeUndefined()

    // Closing now (dirty) opens discard confirmation dialog
    const confirmSpy = vi.spyOn(window, 'confirm')
    await wrapper.get('[data-testid="dialog-close-btn"]').trigger('click')
    await flushPromises()

    expect(confirmSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="blog-editor-confirm-discard"]').exists()).toBe(true)
    await wrapper.get('[data-testid="blog-editor-confirm-discard"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)

    confirmSpy.mockRestore()
    wrapper.unmount()
  })

  it('keeps edits and optimistic revision on validation/upload failures and supports partial multi-image failures and reloadLatest', async () => {
    const post: BlogPost = {
      id: 25,
      cover_image: `/api/v1/blog/images/${UUID_1}`,
      slug: 'failure-handling',
      title: 'Failure Handling',
      description: 'Desc',
      markdown: 'Initial body',
      revision: 8,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-04T10:00:00Z',
    }

    mocks.adminImage.mockResolvedValueOnce(new Blob(['orig-cover'], { type: 'image/png' }))

    const wrapper = mountEditor(post)
    await flushPromises()

    // Edit markdown locally and select a range inside it
    const textareaWrapper = wrapper.get('[data-testid="blog-editor-markdown"]')
    await textareaWrapper.setValue('Locally edited body')
    const textarea = textareaWrapper.element as HTMLTextAreaElement
    textarea.focus()
    textarea.setSelectionRange(8, 14) // "edited"
    await textareaWrapper.trigger('select')

    // Cover section appears after title and slug fields for discoverable first-upload flow
    const titleEl = wrapper.get('[data-testid="blog-editor-title"]').element
    const slugEl = wrapper.get('[data-testid="blog-editor-slug"]').element
    const coverEl = wrapper.get('[data-testid="blog-editor-cover-section"]').element
    expect(Boolean(titleEl.compareDocumentPosition(coverEl) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true)
    expect(Boolean(slugEl.compareDocumentPosition(coverEl) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true)

    // 1. Oversized cover file rejected client-side without calling API
    const coverInput = wrapper.get('[data-testid="blog-editor-cover-input"]').element as HTMLInputElement
    selectFilesOnInput(coverInput, [makeFile('too-big.png', 'image/png', MAX_BLOG_IMAGE_BYTES + 1)])
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-cover-error"]').text()).toContain(
      'blog.media.imageTooLarge'
    )
    expect(mocks.uploadImage).not.toHaveBeenCalled()

    // 2. Unsupported inline file rejected client-side, preserving selection
    const imageInput = wrapper.get('[data-testid="blog-editor-image-input"]').element as HTMLInputElement
    selectFilesOnInput(imageInput, [makeFile('bad.svg', 'image/svg+xml', 100)])
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-media-error"]').text()).toContain(
      'blog.media.unsupportedType'
    )
    expect(mocks.uploadImage).not.toHaveBeenCalled()
    expect(textarea.selectionStart).toBe(8)
    expect(textarea.selectionEnd).toBe(14)

    // 2b. Server inline upload failure preserves in-progress edits AND selection range
    mocks.uploadImage.mockRejectedValueOnce({ status: 413 })
    selectFilesOnInput(imageInput, [makeFile('server-too-big.png', 'image/png', 100)])
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-media-error"]').text()).toContain(
      'blog.media.imageTooLarge'
    )
    expect(textarea.value).toBe('Locally edited body')
    expect(textarea.selectionStart).toBe(8)
    expect(textarea.selectionEnd).toBe(14)

    // 3. Server upload error on cover keeps edits and original cover intact
    mocks.uploadImage.mockRejectedValueOnce({ status: 400, reason: 'BLOG_INVALID' })
    selectFilesOnInput(coverInput, [makeFile('corrupt.png', 'image/png', 100)])
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-cover-error"]').text()).toContain(
      'blog.media.invalidImage'
    )
    expect((wrapper.get('[data-testid="blog-editor-markdown"]').element as HTMLTextAreaElement).value).toBe(
      'Locally edited body'
    )
    expect(wrapper.get('[data-testid="blog-editor-cover-image"]').attributes('src')).toBe('blob:test-1')

    // 4. Partial multi-image failure inserts succeeded image AND shows partial failure message
    mocks.uploadImage
      .mockResolvedValueOnce(`/api/v1/blog/images/${UUID_2}`)
      .mockRejectedValueOnce(new Error('network down'))
    mocks.adminImage.mockResolvedValueOnce(new Blob(['ok-img'], { type: 'image/png' }))

    selectFilesOnInput(imageInput, [
      makeFile('good-shot.png', 'image/png'),
      makeFile('failed-shot.png', 'image/png'),
    ])
    await flushPromises()

    const mdAfterPartial = (wrapper.get('[data-testid="blog-editor-markdown"]').element as HTMLTextAreaElement).value
    expect(mdAfterPartial).toBe(`Locally \n\n![good shot](/api/v1/blog/images/${UUID_2})\n\n body`)
    expect(wrapper.get('[data-testid="blog-editor-media-error"]').text()).toContain(
      'blog.media.partialUploadError uploaded=1 failed=1'
    )

    // 5. Optimistic revision 8 is preserved on save -> handles 409 conflict & reloadLatest
    mocks.savePost.mockRejectedValueOnce({ status: 409, reason: 'BLOG_CONFLICT' })
    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(mocks.savePost).toHaveBeenCalledWith(
      expect.objectContaining({
        revision: 8,
        cover_image: `/api/v1/blog/images/${UUID_1}`,
      }),
      25
    )
    expect(wrapper.get('[data-testid="blog-editor-alert"]').text()).toContain('blog.conflictError')

    const latestFromServer: BlogPost = {
      ...post,
      revision: 10,
      cover_image: `/api/v1/blog/images/${UUID_3}`,
      markdown: 'Server latest body',
    }
    mocks.adminPost.mockResolvedValueOnce(latestFromServer)
    mocks.adminImage.mockResolvedValueOnce(new Blob(['latest-cover'], { type: 'image/webp' }))

    await wrapper.get('[data-testid="blog-editor-reload-latest"]').trigger('click')
    await flushPromises()

    expect(mocks.adminPost).toHaveBeenCalledWith(25)
    expect(mocks.adminImage).toHaveBeenCalledWith(25, UUID_3, expect.any(AbortSignal))
    expect((wrapper.get('[data-testid="blog-editor-markdown"]').element as HTMLTextAreaElement).value).toBe(
      'Server latest body'
    )

    wrapper.unmount()
  })

  it('safely discards late upload resolutions after modal unmounts', async () => {
    const post: BlogPost = {
      id: 30,
      cover_image: '',
      slug: 'unmount-safety',
      title: 'Unmount Safety',
      description: '',
      markdown: 'Body',
      revision: 1,
      status: 'draft',
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-04T10:00:00Z',
    }

    const pendingCover = createDeferred<string>()
    mocks.uploadImage.mockReturnValueOnce(pendingCover.promise)

    const wrapper = mountEditor(post)
    await flushPromises()

    const coverInput = wrapper.get('[data-testid="blog-editor-cover-input"]').element as HTMLInputElement
    selectFilesOnInput(coverInput, [makeFile('late.png', 'image/png')])
    await flushPromises()

    wrapper.unmount()

    // Resolving after unmount should not throw or invoke showSuccess/adminImage
    pendingCover.resolve(`/api/v1/blog/images/${UUID_1}`)
    await flushPromises()

    expect(mocks.showSuccess).not.toHaveBeenCalled()
    expect(mocks.adminImage).not.toHaveBeenCalled()
  })
})
