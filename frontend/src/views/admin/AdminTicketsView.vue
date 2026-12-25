<template>
  <AppLayout>
    <TicketChatWorkspace
      mode="admin"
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
      @select-ticket="openTicketDetail"
      @back="clearActiveTicket"
      @update:page="handlePageChange"
      @reply="handleReply"
      @close-ticket="handleCloseTicket"
    >
      <template #admin-actions>
        <Select
          :model-value="routeFilter"
          :options="routeOptions"
          :aria-label="t('tickets.routing.filter')"
          data-testid="admin-tickets-route-filter"
          @update:model-value="selectRoute"
        />
        <div class="flex flex-wrap gap-2">
          <TicketAISettingsDialog />
          <TicketAISettingsDialog routing />
        </div>
      </template>
    </TicketChatWorkspace>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import { adminTicketsAPI, type TicketRoute } from '@/api/supportTickets'
import TicketAISettingsDialog from '@/components/tickets/TicketAISettingsDialog.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import TicketChatWorkspace from '@/components/tickets/TicketChatWorkspace.vue'
import { useTicketWorkspace } from '@/composables/useTicketWorkspace'

const {
  tickets,
  loading,
  listError,
  statusFilter,
  routeFilter,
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
  handleReply,
  handleCloseTicket,
} = useTicketWorkspace({
  mode: 'admin',
  api: adminTicketsAPI,
})

const { t } = useI18n()
const routes: TicketRoute[] = ['billing', 'engineering', 'pending', 'failed']
const routeOptions = computed(() => [
  { value: '', label: t('tickets.routing.all') },
  ...routes.map(value => ({ value, label: t(`tickets.routing.${value}`) })),
])

function selectRoute(value: unknown) {
  routeFilter.value = routes.find(route => route === value) ?? ''
  handleFilterChange()
}

onMounted(() => {
  void loadTickets()
})
</script>
