import { buildApiUrl } from '@/api/url'

export const DEFAULT_BLOG_COVER = '/blog-assets/default-cover.webp'

const uploadedImage = /^\/api\/v1\/blog\/images\/([\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12})$/i

export function blogImageId(path?: string | null): string | undefined {
  return typeof path === 'string' ? uploadedImage.exec(path)?.[1] : undefined
}

export function blogCoverUrl(cover?: string | null): string {
  return cover && blogImageId(cover) ? buildApiUrl(cover) : DEFAULT_BLOG_COVER
}
