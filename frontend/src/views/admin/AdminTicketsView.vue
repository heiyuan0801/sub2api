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
        <TicketAISettingsDialog />
      </template>
    </TicketChatWorkspace>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { adminTicketsAPI } from '@/api/supportTickets'
import TicketAISettingsDialog from '@/components/tickets/TicketAISettingsDialog.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import TicketChatWorkspace from '@/components/tickets/TicketChatWorkspace.vue'
import { useTicketWorkspace } from '@/composables/useTicketWorkspace'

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
  handleReply,
  handleCloseTicket,
} = useTicketWorkspace({
  mode: 'admin',
  api: adminTicketsAPI,
})

onMounted(() => {
  void loadTickets()
})
</script>
