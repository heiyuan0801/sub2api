import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  adminPosts: vi.fn(),
  adminPost: vi.fn(),
  savePost: vi.fn(),
  setPublished: vi.fn(),
  deletePost: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/blog', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/api/blog')>(),
  blogAPI: {
    adminPosts: mocks.adminPosts,
    adminPost: mocks.adminPost,
    savePost: mocks.savePost,
    setPublished: mocks.setPublished,
    deletePost: mocks.deletePost,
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
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      `${key}${params ? ` ${Object.entries(params).map(([k, v]) => `${k}=${v}`).join(' ')}` : ''}`,
  }),
}))

import BlogManagementView from '../BlogManagementView.vue'
import BlogEditorModal from '@/components/admin/BlogEditorModal.vue'

const baseDialogStub = {
  props: ['show', 'title'],
  emits: ['close'],
  template:
    '<div v-if="show" data-testid="dialog-stub"><header>{{ title }}</header><slot /><div data-testid="dialog-footer"><slot name="footer" /></div></div>',
}

describe('Admin blog management and editor', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('BlogManagementView renders empty state, then lists posts and supports withdraw and delete with revision', async () => {
    mocks.adminPosts.mockResolvedValueOnce({ items: [], total: 0, page: 1, page_size: 20 })

    const wrapper = mount(BlogManagementView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          BaseDialog: baseDialogStub,
        },
      },
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="admin-blog-empty"]').exists()).toBe(true)
    wrapper.unmount()

    const publishedSummary = {
      id: 5,
      slug: 'release-v2',
      title: 'Release v2',
      description: 'Major update',
      revision: 4,
      status: 'published' as const,
      published_revision: 3,
      published_slug: 'release-v2',
      updated_at: '2026-12-03T10:00:00Z',
    }
    mocks.adminPosts.mockResolvedValueOnce({
      items: [publishedSummary],
      total: 1,
      page: 1,
      page_size: 20,
    })

    const listWrapper = mount(BlogManagementView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          BaseDialog: baseDialogStub,
        },
      },
    })
    await flushPromises()

    expect(listWrapper.text()).toContain('Release v2')
    expect(listWrapper.text()).toContain('blog.unpublishedChanges')

    // Withdraw passes exact revision
    mocks.setPublished.mockResolvedValueOnce({ ...publishedSummary, status: 'offline', revision: 5, published_revision: 0 })
    mocks.adminPosts.mockResolvedValueOnce({
      items: [{ ...publishedSummary, status: 'offline', revision: 5, published_revision: 0 }],
      total: 1,
      page: 1,
      page_size: 20,
    })

    await listWrapper.get('[data-testid="admin-blog-withdraw-5"]').trigger('click')
    await listWrapper.get('[data-testid="admin-blog-confirm-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.setPublished).toHaveBeenCalledWith(5, 4, false)

    // Delete handles revision conflict cleanly and allows reloading latest
    mocks.deletePost.mockRejectedValueOnce({ status: 409, reason: 'BLOG_CONFLICT' })
    await listWrapper.get('[data-testid="admin-blog-delete-5"]').trigger('click')
    await listWrapper.get('[data-testid="admin-blog-confirm-submit"]').trigger('click')
    await flushPromises()

    expect(mocks.deletePost).toHaveBeenCalledWith(5, 5)
    expect(listWrapper.find('[data-testid="admin-blog-confirm-alert"]').text()).toContain('blog.conflictError')

    mocks.adminPosts.mockResolvedValueOnce({ items: [], total: 0, page: 1, page_size: 20 })
    await listWrapper.get('[data-testid="admin-blog-confirm-reload"]').trigger('click')
    await flushPromises()

    expect(mocks.adminPosts).toHaveBeenCalledTimes(4)
    listWrapper.unmount()
  })

  it('BlogEditorModal saves draft without publishing, publishes on explicit publish, and sanitizes preview', async () => {
    const wrapper = mount(BlogEditorModal, {
      global: {
        stubs: { BaseDialog: baseDialogStub },
      },
    })

    await wrapper.get('[data-testid="blog-editor-title"] input').setValue('Draft Title')
    await wrapper.get('[data-testid="blog-editor-slug"] input').setValue('Draft-Title')
    await wrapper.get('[data-testid="blog-editor-description"] textarea').setValue('Short summary')
    await wrapper.get('[data-testid="blog-editor-markdown"]').setValue('# Heading\n\nSafe text\n\n<script>alert(1)</script>')

    // Wait past preview debounce
    await new Promise((resolve) => setTimeout(resolve, 150))
    await flushPromises()

    const previewHtml = wrapper.get('[data-testid="blog-editor-preview"]').html()
    expect(previewHtml).toContain('Safe text')
    expect(previewHtml).not.toContain('<script')

    const savedDraft = {
      id: 9,
      slug: 'draft-title',
      title: 'Draft Title',
      description: 'Short summary',
      markdown: '# Heading\n\nSafe text\n\n<script>alert(1)</script>',
      revision: 1,
      status: 'draft' as const,
      published_revision: 0,
      published_slug: '',
      updated_at: '2026-12-03T11:00:00Z',
    }
    mocks.savePost.mockResolvedValueOnce(savedDraft)

    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(mocks.savePost).toHaveBeenCalledWith(
      {
        slug: 'draft-title',
        title: 'Draft Title',
        description: 'Short summary',
        markdown: '# Heading\n\nSafe text\n\n<script>alert(1)</script>',
        revision: 0,
      },
      undefined
    )
    expect(mocks.setPublished).not.toHaveBeenCalled()

    // Explicit publish calls setPublished with the saved revision
    mocks.setPublished.mockResolvedValueOnce({
      ...savedDraft,
      revision: 2,
      status: 'published',
      published_revision: 2,
      published_slug: 'draft-title',
    })

    await wrapper.get('[data-testid="blog-editor-publish"]').trigger('click')
    await flushPromises()

    expect(mocks.setPublished).toHaveBeenCalledWith(9, 1, true)
    wrapper.unmount()
  })

  it('BlogEditorModal handles revision conflict with reload latest and uses dialog for unsaved discard', async () => {
    const initialPost = {
      id: 12,
      slug: 'existing-post',
      title: 'Existing Post',
      description: 'Original',
      markdown: 'Original body',
      revision: 3,
      status: 'published' as const,
      published_revision: 3,
      published_slug: 'existing-post',
      updated_at: '2026-12-03T11:00:00Z',
    }

    const wrapper = mount(BlogEditorModal, {
      props: { post: initialPost },
      global: {
        stubs: { BaseDialog: baseDialogStub },
      },
    })

    await wrapper.get('[data-testid="blog-editor-title"] input').setValue('Edited Locally')

    // Triggering save draft with stale revision hits BLOG_CONFLICT
    mocks.savePost.mockRejectedValueOnce({ status: 409, reason: 'BLOG_CONFLICT' })
    await wrapper.get('[data-testid="blog-editor-save-draft"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="blog-editor-alert"]').text()).toContain('blog.conflictError')

    // Reload latest fetches fresh revision from server
    const serverLatest = {
      ...initialPost,
      title: 'Updated On Server',
      revision: 5,
    }
    mocks.adminPost.mockResolvedValueOnce(serverLatest)
    await wrapper.get('[data-testid="blog-editor-reload-latest"]').trigger('click')
    await flushPromises()

    expect(mocks.adminPost).toHaveBeenCalledWith(12)
    expect((wrapper.get('[data-testid="blog-editor-title"] input').element as HTMLInputElement).value).toBe('Updated On Server')

    // Dirty close opens editorial confirmation dialog instead of window.confirm
    const confirmSpy = vi.spyOn(window, 'confirm')
    await wrapper.get('[data-testid="blog-editor-title"] input').setValue('Unsaved Edit')
    const cancelButton = wrapper.findAll('button').find((btn) => btn.text().includes('common.cancel'))
    expect(cancelButton).toBeDefined()
    await cancelButton!.trigger('click')
    await flushPromises()

    expect(confirmSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="blog-editor-confirm-discard"]').exists()).toBe(true)

    await wrapper.get('[data-testid="blog-editor-confirm-discard"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    confirmSpy.mockRestore()
    wrapper.unmount()
  })
})
