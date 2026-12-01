<template>
  <!-- 后台内嵌形态:?embedded=1 且已登录,套完整后台布局 -->
  <AppLayout v-if="isEmbedded">
    <PlazaCatalog :response="data" :loading="loading" :error="loadFailed" embedded @retry="loadCatalog" />
  </AppLayout>

  <!-- 独立形态使用与首页一致的公开站点导航。 -->
  <div v-else class="public-model-plaza">
    <PublicSiteHeader />
    <main>
      <PlazaCatalog :response="data" :loading="loading" :error="loadFailed" @retry="loadCatalog" />
    </main>
    <PublicSiteFooter />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import PublicSiteHeader from '@/components/public/PublicSiteHeader.vue'
import PublicSiteFooter from '@/components/public/PublicSiteFooter.vue'
import PlazaCatalog from '@/components/modelPlaza/PlazaCatalog.vue'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const { locale } = useI18n()

// embedded=1 但未登录(如转发的链接)自动降级为独立形态。
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)

const data = ref<ModelPlazaResponse | null>(null)
const loading = ref(true)
const loadFailed = ref(false)
const viewer = computed(() => authStore.isAuthenticated ? authStore.user?.id ?? true : null)
let currentRequest: AbortController | undefined

async function loadCatalog() {
  currentRequest?.abort()
  const request = new AbortController()
  currentRequest = request
  loading.value = true
  loadFailed.value = false
  try {
    const response = await getModelPlaza({ signal: request.signal })
    if (!request.signal.aborted) data.value = response
  } catch {
    if (!request.signal.aborted) loadFailed.value = true
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

watch([locale, viewer], ([, account], previous) => {
  if (previous && previous[1] !== account) data.value = null
  void loadCatalog()
}, { immediate: true })

onMounted(() => {
  void appStore.fetchPublicSettings()
})
onBeforeUnmount(() => currentRequest?.abort())
</script>

<style scoped>
.public-model-plaza {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  background: #f5f5f7;
  color: #1d1d1f;
}

.public-model-plaza > main { flex: 1; }

.dark .public-model-plaza {
  background: #101011;
  color: #f5f5f7;
}
</style>
