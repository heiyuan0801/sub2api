<template>
  <AppLayout>
    <TicketChatWorkspace
      mode="user"
      :tickets="tickets"
      :list-loading="loading"
      :list-error="listError"
      v-model:status-filter="statusFilter"
      :page="pagination.page"
      :page-size="pagination.page_size"
      :total="pagination.total"
      :active-ticket="activeTicket"
      :messages="activeMessages"
      :detail-loading="detailLoading"
      :can-act="detailReady"
      :submitting="replySubmitting"
      :closing="closingTicket"
      :handing-off="handingOff"
      @handoff="handleHandoff"
      :detail-error="detailError"
      :reply-success-token="replySuccessToken"
      @filter-change="handleFilterChange"
      @refresh="loadTickets()"
      @create="openCreateModal()"
      @select-ticket="openTicketDetail"
      @back="clearActiveTicket"
      @update:page="handlePageChange"
      @reply="handleReply"
      @close-ticket="handleCloseTicket"
    />

    <!-- Create Ticket Modal -->
    <AModal
      v-model:visible="createModalVisible"
      :title="t('tickets.createModalTitle')"
      :width="modalWidth"
      :footer="false"
      unmount-on-close
      @cancel="closeCreateModal"
    >
      <form class="space-y-4" data-testid="ticket-create-form" @submit.prevent="submitCreateTicket">
        <AAlert v-if="createError" type="error" :show-icon="true" data-testid="ticket-create-error">
          {{ createError }}
        </AAlert>

        <div class="space-y-1.5">
          <label for="ticket-subject-input" class="block text-sm font-medium text-foreground">
            {{ t('tickets.fields.subject') }} <span class="text-destructive">*</span>
          </label>
          <AInput
            :input-attrs="{ id: 'ticket-subject-input' }"
            v-model="createForm.subject"
            :max-length="TICKET_LIMITS.subjectMax"
            show-word-limit
            :placeholder="t('tickets.placeholders.subject')"
            :disabled="creating"
            data-testid="ticket-subject-input"
          />
          <p v-if="createFieldErrors.subject" class="text-xs text-destructive" data-testid="ticket-subject-error">
            {{ createFieldErrors.subject }}
          </p>
        </div>

        <div class="space-y-1.5">
          <label for="ticket-request-id-input" class="block text-sm font-medium text-foreground">
            {{ t('tickets.fields.requestId') }}
            <span class="text-xs font-normal text-muted-foreground">({{ t('common.optional') }})</span>
          </label>
          <AInput
            :input-attrs="{ id: 'ticket-request-id-input' }"
            v-model="createForm.request_id"
            :max-length="TICKET_LIMITS.requestIdMax"
            show-word-limit
            :placeholder="t('tickets.placeholders.requestId')"
            :disabled="creating"
            data-testid="ticket-request-id-input"
          />
          <p v-if="createFieldErrors.request_id" class="text-xs text-destructive" data-testid="ticket-request-id-error">
            {{ createFieldErrors.request_id }}
          </p>
        </div>

        <div class="space-y-1.5">
          <label for="ticket-body-input" class="block text-sm font-medium text-foreground">
            {{ t('tickets.fields.body') }}
            <span class="text-xs font-normal text-muted-foreground">({{ t('tickets.bodyOrImagesHint') }})</span>
          </label>
          <div @paste="handleCreatePaste">
            <ATextarea
              :textarea-attrs="{ id: 'ticket-body-input' }"
              v-model="createForm.body"
              :max-length="TICKET_LIMITS.bodyMax"
              show-word-limit
              :auto-size="{ minRows: 5, maxRows: 10 }"
              :placeholder="t('tickets.placeholders.body')"
              :disabled="creating"
              data-testid="ticket-body-input"
            />
          </div>
          <p v-if="createFieldErrors.body" class="text-xs text-destructive" data-testid="ticket-body-error">
            {{ createFieldErrors.body }}
          </p>
        </div>

        <div
          v-if="aiAvailable"
          class="rounded-lg border border-[var(--app-border-subtle)] bg-[var(--app-surface-subtle)] p-3"
          data-testid="ticket-ai-option"
        >
          <ACheckbox v-model="useAI" :disabled="creating" data-testid="ticket-use-ai">
            <span class="text-sm font-medium">{{ t('tickets.ai.optIn') }}</span>
          </ACheckbox>
          <p class="mt-1 pl-6 text-xs leading-relaxed text-muted-foreground">
            {{ t('tickets.ai.disclosure') }}
          </p>
        </div>

        <div
          v-if="routingAvailable"
          class="rounded-lg border border-[var(--app-border-subtle)] bg-[var(--app-surface-subtle)] p-3"
        >
          <ACheckbox v-model="useRouting" :disabled="creating" data-testid="ticket-use-routing">
            <span class="text-sm font-medium">{{ t('tickets.routing.optIn') }}</span>
          </ACheckbox>
          <p class="mt-1 pl-6 text-xs leading-relaxed text-muted-foreground">
            {{ t('tickets.routing.disclosure') }}
          </p>
        </div>

        <!-- Optional initial images upload / paste -->
        <div class="space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm font-medium text-foreground">
              {{ t('tickets.fields.images') }}
              <span class="text-xs font-normal text-muted-foreground">
                ({{ t('tickets.imagesCount', { count: createImageDraft.count.value, max: TICKET_LIMITS.maxImages }) }})
              </span>
            </span>

            <input
              ref="createFileInputRef"
              type="file"
              :accept="TICKET_IMAGE_ACCEPT"
              multiple
              class="sr-only"
              tabindex="-1"
              :disabled="creating || createImageDraft.isFull.value"
              data-testid="ticket-create-file-input"
              @change="handleCreateFileInputChange"
            />

            <AButton
              type="outline"
              size="small"
              class="min-h-[34px]"
              :disabled="creating || createImageDraft.isFull.value"
              :aria-label="t('tickets.attachImagesAria', { max: TICKET_LIMITS.maxImages })"
              data-testid="ticket-create-upload-btn"
              @click="triggerCreateFilePicker"
            >
              <template #icon>
                <ImagePlus :size="15" aria-hidden="true" />
              </template>
              {{ t('tickets.attachImages') }}
            </AButton>
          </div>

          <p class="text-xs text-muted-foreground">
            {{ t('tickets.pasteOrUploadHint', { max: TICKET_LIMITS.maxImages, size: maxImageSizeMb }) }}
          </p>

          <TicketPendingImageList
            :items="createImageDraft.items.value"
            :disabled="creating"
            test-id-prefix="ticket-create"
            @remove="createImageDraft.remove"
            @preview="openCreateImagePreview"
          />

          <p
            v-if="createImageDraft.error.value"
            class="text-xs text-destructive"
            data-testid="ticket-create-image-error"
          >
            {{ createImageDraft.error.value }}
          </p>
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2 pt-2">
          <AButton type="outline" :disabled="creating" @click="closeCreateModal">
            {{ t('common.cancel') }}
          </AButton>
          <AButton
            type="primary"
            html-type="submit"
            :loading="creating"
            data-testid="ticket-create-submit-btn"
          >
            {{ t('tickets.submitTicket') }}
          </AButton>
        </div>
      </form>
    </AModal>

    <!-- Preview modal for pending images inside create dialog -->
    <TicketImagePreviewModal
      v-model:visible="createPreviewVisible"
      :items="createPreviewItems"
      :initial-index="createPreviewIndex"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useWindowSize } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ImagePlus } from '@lucide/vue'
import ACheckbox from '@arco-design/web-vue/es/checkbox'
import '@arco-design/web-vue/es/checkbox/style/css.js'
import AAlert from '@arco-design/web-vue/es/alert'
import AButton from '@arco-design/web-vue/es/button'
import AInput from '@arco-design/web-vue/es/input'
import AModal from '@arco-design/web-vue/es/modal'
import ATextarea from '@arco-design/web-vue/es/textarea'
import '@arco-design/web-vue/es/alert/style/css.js'
import '@arco-design/web-vue/es/button/style/css.js'
import '@arco-design/web-vue/es/input/style/css.js'
import '@arco-design/web-vue/es/modal/style/css.js'
import '@arco-design/web-vue/es/textarea/style/css.js'
import {
  TICKET_IMAGE_ACCEPT,
  TICKET_LIMITS,
  extractTicketErrorMessage,
  userTicketsAPI,
} from '@/api/supportTickets'
import AppLayout from '@/components/layout/AppLayout.vue'
import TicketChatWorkspace from '@/components/tickets/TicketChatWorkspace.vue'
import TicketImagePreviewModal, {
  type TicketPreviewImageItem,
} from '@/components/tickets/TicketImagePreviewModal.vue'
import TicketPendingImageList from '@/components/tickets/TicketPendingImageList.vue'
import { useTicketImageDraft } from '@/composables/useTicketImageDraft'
import { useTicketWorkspace } from '@/composables/useTicketWorkspace'
import { useAppStore } from '@/stores/app'
import {
  extractClipboardImageFiles,
  type PendingTicketImage,
} from '@/utils/ticketImages'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const { width: viewportWidth } = useWindowSize()

const modalWidth = computed(() => (viewportWidth.value < 640 ? 'calc(100vw - 24px)' : 580))
const maxImageSizeMb = Math.round(TICKET_LIMITS.maxImageBytes / (1024 * 1024))

const {
  tickets,
  loading,
  listError,
  statusFilter,
  pagination,
  activeTicket,
  activeMessages,
  detailLoading,
  detailReady,
  detailError,
  replySubmitting,
  closingTicket,
  handingOff,
  handleHandoff,
  replySuccessToken,
  loadTickets,
  handleFilterChange,
  handlePageChange,
  openTicketDetail,
  clearActiveTicket,
  selectCreatedTicket,
  handleReply,
  handleCloseTicket,
} = useTicketWorkspace({
  mode: 'user',
  api: userTicketsAPI,
})

const routingAvailable = ref(false)
const useRouting = ref(false)
const aiAvailable = ref(false)
const useAI = ref(true)
const createModalVisible = ref(false)
const creating = ref(false)
const createError = ref('')
const createFileInputRef = ref<HTMLInputElement | null>(null)
const createImageDraft = useTicketImageDraft()
const createPreviewVisible = ref(false)
const createPreviewItems = ref<TicketPreviewImageItem[]>([])
const createPreviewIndex = ref(0)

const createForm = reactive({
  subject: '',
  request_id: '',
  body: '',
})
const createFieldErrors = reactive({
  subject: '',
  request_id: '',
  body: '',
})

const resetCreateErrors = () => {
  createError.value = ''
  createFieldErrors.subject = ''
  createFieldErrors.request_id = ''
  createFieldErrors.body = ''
  createImageDraft.clearError()
}

const openCreateModal = (prefillRequestId?: string) => {
  useRouting.value = false
  resetCreateErrors()
  if (typeof prefillRequestId === 'string') {
    createForm.request_id = prefillRequestId.trim().slice(0, TICKET_LIMITS.requestIdMax)
  }
  createModalVisible.value = true
}

const closeCreateModal = () => {
  createModalVisible.value = false
  createPreviewVisible.value = false
  resetCreateErrors()
}

const triggerCreateFilePicker = () => {
  if (creating.value || createImageDraft.isFull.value) return
  createFileInputRef.value?.click()
}

const handleCreateFileInputChange = async (event: Event) => {
  const input = event.target as HTMLInputElement | null
  if (!input?.files || input.files.length === 0) return
  await createImageDraft.addFiles(input.files)
  input.value = ''
  if (createFieldErrors.body && createImageDraft.count.value > 0) {
    createFieldErrors.body = ''
  }
}

const handleCreatePaste = async (event: ClipboardEvent) => {
  if (creating.value) return
  const files = extractClipboardImageFiles(event.clipboardData)
  if (files.length === 0) return
  const plainText = event.clipboardData?.getData('text/plain') ?? ''
  if (!plainText) {
    event.preventDefault()
  }
  await createImageDraft.addFiles(files)
  if (createFieldErrors.body && createImageDraft.count.value > 0) {
    createFieldErrors.body = ''
  }
}

const openCreateImagePreview = (clicked: PendingTicketImage) => {
  createPreviewItems.value = createImageDraft.items.value.map((item) => ({
    url: item.previewUrl,
    name: item.name,
    size: item.size,
  }))
  const idx = createImageDraft.items.value.findIndex((item) => item.uid === clicked.uid)
  createPreviewIndex.value = Math.max(0, idx)
  createPreviewVisible.value = true
}

const validateCreateForm = (): boolean => {
  resetCreateErrors()
  const subject = createForm.subject.trim()
  const body = createForm.body
  const requestId = createForm.request_id.trim()
  const files = createImageDraft.getFiles()
  let ok = true

  if (!subject) {
    createFieldErrors.subject = t('tickets.validation.subjectRequired')
    ok = false
  } else if (subject.length > TICKET_LIMITS.subjectMax) {
    createFieldErrors.subject = t('tickets.validation.subjectTooLong', { max: TICKET_LIMITS.subjectMax })
    ok = false
  }

  if (requestId.length > TICKET_LIMITS.requestIdMax) {
    createFieldErrors.request_id = t('tickets.validation.requestIdTooLong', { max: TICKET_LIMITS.requestIdMax })
    ok = false
  }

  if (!body.trim() && files.length === 0) {
    createFieldErrors.body = t('tickets.validation.bodyOrImagesRequired')
    ok = false
  } else if (body.length > TICKET_LIMITS.bodyMax) {
    createFieldErrors.body = t('tickets.validation.bodyTooLong', { max: TICKET_LIMITS.bodyMax })
    ok = false
  }

  return ok
}

const submitCreateTicket = async () => {
  if (creating.value || !validateCreateForm()) return
  creating.value = true
  createError.value = ''
  try {
    const files = createImageDraft.getFiles()
    const body = createForm.body.trim() ? createForm.body : ''
    const res = await userTicketsAPI.create({
      subject: createForm.subject,
      body,
      request_id: createForm.request_id,
      ...(files.length > 0 && { images: files }),
      ...(aiAvailable.value && useAI.value && { use_ai: true }),
      ...(routingAvailable.value && useRouting.value && { use_routing: true }),
    })
    createForm.subject = ''
    createForm.request_id = ''
    createForm.body = ''
    createImageDraft.clear()
    createModalVisible.value = false
    createPreviewVisible.value = false
    appStore.showSuccess(t('tickets.createdSuccess'))
    selectCreatedTicket(res)
    void loadTickets({ silent: true })
  } catch (error) {
    createError.value = extractTicketErrorMessage(error, t('tickets.errors.createFailed'))
  } finally {
    creating.value = false
  }
}

const applyQueryPrefill = () => {
  const raw = route.query.request_id
  const value =
    typeof raw === 'string'
      ? raw.trim()
      : Array.isArray(raw) && typeof raw[0] === 'string'
        ? raw[0].trim()
        : ''
  if (value) {
    openCreateModal(value)
  }
}

watch(() => route.query.request_id, applyQueryPrefill)

onMounted(() => {
  void userTicketsAPI.aiAvailability().then(({ enabled, routing_enabled }) => {
    routingAvailable.value = !!routing_enabled
    aiAvailable.value = enabled
  }).catch(() => { /* Keep human support usable if AI settings are unavailable. */ })
  applyQueryPrefill()
  void loadTickets()
})
</script>
