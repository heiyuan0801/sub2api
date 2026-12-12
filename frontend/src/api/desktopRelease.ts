import { apiClient } from './client'

export interface DesktopAsset {
  name: string
  size: number
  download_url: string
}

export interface DesktopPackage {
  platform: 'macos' | 'windows'
  arch: 'arm64' | 'x64'
  installer?: DesktopAsset
  archive?: DesktopAsset
}

export interface DesktopRelease {
  tag: string
  published_at: string
  notes: string
  url: string
  checksums?: string
  packages: DesktopPackage[]
  stale: boolean
}

export async function getDesktopRelease(signal?: AbortSignal) {
  const { data } = await apiClient.get<DesktopRelease>('/settings/desktop-release', { signal })
  return data
}
