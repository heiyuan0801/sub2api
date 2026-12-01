<template>
  <AppLayout>
    <div class="space-y-4">
      <!-- Header -->
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 class="text-xl font-semibold tracking-tight text-foreground">
            {{ t('payment.admin.disputes.title') }}
          </h1>
          <p class="mt-0.5 text-sm text-muted-foreground">
            {{ t('payment.admin.disputes.subtitle') }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <Button as-child variant="outline" size="sm">
            <RouterLink to="/admin/orders">
              {{ t('nav.orderManagement') }}
            </RouterLink>
          </Button>
        </div>
      </div>

      <ATabs
        :active-key="activeTab"
        type="rounded"
        class="arco-disputes-tabs"
        @change="switchTab($event as ActiveTab)"
      >
        <ATabPane key="disputes">
          <template #title>
            <span data-testid="tab-stripe-disputes">{{ t('payment.admin.disputes.tabDisputes') }}</span>
          </template>
        </ATabPane>
        <ATabPane key="exceptions">
          <template #title>
            <span data-testid="tab-stripe-exceptions">{{ t('payment.admin.disputes.tabExceptions') }}</span>
          </template>
        </ATabPane>
      </ATabs>

      <!-- ==================== Disputes Tab ==================== -->
      <template v-if="activeTab === 'disputes'">
        <AAlert type="warning" :show-icon="true" class="rounded-xl text-xs">
          {{ t('payment.admin.disputes.policyNote') }}
        </AAlert>

        <!-- Filters -->
        <div class="rounded-xl border border-border bg-card p-3.5 shadow-card">
          <div class="flex flex-wrap items-center gap-2.5">
            <Select
              v-model="disputeFilters.status"
              :options="disputeStatusOptions"
              class="w-full sm:w-48"
              @change="onDisputeFilterChange"
            />
            <Select
              v-model="disputeFilters.match_status"
              :options="matchStatusOptions"
              class="w-full sm:w-40"
              @change="onDisputeFilterChange"
            />
            <Select
              v-model="disputeFilters.restricted"
              :options="restrictedOptions"
              class="w-full sm:w-40"
              @change="onDisputeFilterChange"
            />
            <div class="flex flex-1 items-center justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                size="icon"
                :disabled="disputesLoading"
                :title="t('common.refresh')"
                @click="loadDisputes"
              >
                <Icon name="refresh" size="sm" :class="disputesLoading ? 'animate-spin' : ''" />
              </Button>
            </div>
          </div>
        </div>

        <!-- Disputes Table -->
        <ATable
          :data="disputes"
          :loading="disputesLoading"
          :pagination="false"
          :bordered="false"
          :scroll="{ x: 1220 }"
          row-key="id"
          size="small"
          data-testid="stripe-disputes-table"
          class="stripe-admin-table min-w-0 overflow-hidden rounded-xl border border-border bg-card shadow-card"
        >
          <template #empty>
            <AEmpty :description="t('payment.admin.disputes.empty')" />
          </template>
          <template #columns>
            <ATableColumn data-index="stripe_dispute_id" :title="t('payment.admin.disputes.columns.disputeId')" :width="170">
              <template #cell="{ record: row }">
                <div class="break-all font-mono text-xs font-medium text-foreground">{{ row.stripe_dispute_id }}</div>
                <div class="mt-0.5 font-mono text-[11px] text-muted-foreground">#{{ row.id }}</div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="status" :title="t('payment.admin.disputes.columns.status')" :width="120">
              <template #cell="{ record: row }">
                <ATag size="small" :color="disputeStatusTagColor(row.status)" bordered :title="row.status">
                  {{ stripeCodeLabel('disputes.status', row.status) }}
                </ATag>
              </template>
            </ATableColumn>
            <ATableColumn data-index="match_status" :title="t('payment.admin.disputes.columns.match')" :width="85">
              <template #cell="{ record: row }">
                <ATag size="small" :color="row.match_status === 'matched' ? 'green' : 'orange'" bordered>
                  {{ stripeCodeLabel('disputes.matchStatus', row.match_status) }}
                </ATag>
              </template>
            </ATableColumn>
            <ATableColumn data-index="restricted" :title="t('payment.admin.disputes.columns.restriction')" :width="130">
              <template #cell="{ record: row }">
                <ATag size="small" :color="row.restricted ? 'red' : 'gray'" bordered>
                  {{
                    row.restricted
                      ? t('payment.admin.disputes.restrictedBadge')
                      : t('payment.admin.disputes.unrestrictedBadge')
                  }}
                </ATag>
                <div v-if="row.restriction_override" class="mt-1 text-[11px] text-muted-foreground">
                  {{ t('payment.admin.disputes.overrideLabel', { value: stripeCodeLabel('disputes.overrides', row.restriction_override) }) }}
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="amount_major" :title="t('payment.admin.disputes.columns.amount')" :width="100">
              <template #cell="{ record: row }">
                <span class="font-mono text-xs font-medium tabular-nums text-foreground">
                  {{ formatMajorAmount(row.amount_major, row.currency) }}
                </span>
              </template>
            </ATableColumn>
            <ATableColumn data-index="reason" :title="t('payment.admin.disputes.columns.reason')" :width="135">
              <template #cell="{ record: row }">
                <span class="text-xs text-muted-foreground" :title="row.reason">
                  {{ stripeCodeLabel('disputes.reasons', row.reason) }}
                </span>
              </template>
            </ATableColumn>
            <ATableColumn data-index="order_id" :title="t('payment.admin.disputes.columns.order')" :width="110">
              <template #cell="{ record: row }">
                <AButton
                  v-if="row.order_id"
                  type="text"
                  size="mini"
                  class="!h-auto !p-0 font-mono font-medium underline-offset-4 hover:underline"
                  @click="openLinkedOrder(row.order_id)"
                >
                  {{ t('payment.admin.disputes.openOrder', { id: row.order_id }) }}
                </AButton>
                <span v-else class="text-muted-foreground">
                  {{ t('payment.admin.disputes.unlinkedOrder') }}
                </span>
                <div v-if="row.user_id" class="mt-0.5 font-mono text-[11px] text-muted-foreground">
                  {{ t('payment.admin.disputes.columns.user') }} #{{ row.user_id }}
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="alert_status" :title="t('payment.admin.disputes.columns.alert')" :width="95">
              <template #cell="{ record: row }">
                <ATag size="small" :color="alertStatusTagColor(row.alert_status)" bordered>
                  {{ alertStatusLabel(row.alert_status) }}
                </ATag>
              </template>
            </ATableColumn>
            <ATableColumn data-index="updated_at" :title="t('payment.admin.disputes.columns.updatedAt')" :width="145">
              <template #cell="{ record: row }">
                <div class="text-xs tabular-nums text-muted-foreground">
                  <div>{{ formatDateTime(row.updated_at) }}</div>
                  <div v-if="row.last_event_at" class="mt-0.5 text-[11px]">
                    {{ formatDateTime(row.last_event_at) }}
                  </div>
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="actions" :title="t('common.actions')" :width="130" align="right">
              <template #cell="{ record: row }">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  data-testid="dispute-open-detail"
                  class="!h-7 px-2 text-xs text-primary"
                  @click="openDisputeDetail(row as StripeDisputeRecord)"
                >
                  <Icon name="eye" size="sm" />
                  {{ t('payment.admin.disputes.viewDetail') }}
                </Button>
              </template>
            </ATableColumn>
          </template>
        </ATable>

        <Pagination
          v-if="disputePagination.total > 0"
          :page="disputePagination.page"
          :total="disputePagination.total"
          :page-size="disputePagination.page_size"
          @update:page="handleDisputePageChange"
          @update:pageSize="handleDisputePageSizeChange"
        />
      </template>

      <!-- ==================== Exceptions Tab ==================== -->
      <template v-else>
        <!-- Filters -->
        <div class="rounded-xl border border-border bg-card p-3.5 shadow-card">
          <div class="flex flex-wrap items-center gap-2.5">
            <Select
              v-model="exceptionFilters.reason"
              :options="exceptionReasonOptions"
              class="w-full sm:w-64"
              @change="onExceptionFilterChange"
            />
            <div class="w-full sm:w-48">
              <AInput
                v-model="exceptionFilters.order_id"
                :input-attrs="{ inputmode: 'numeric', 'aria-label': t('payment.admin.exceptions.columns.order') }"
                :placeholder="t('payment.admin.exceptions.orderIdPlaceholder')"
                @press-enter="onExceptionFilterChange"
              />
            </div>
            <Button
              type="button"
              variant="outline"
              @click="onExceptionFilterChange"
            >
              {{ t('common.search') }}
            </Button>
            <div class="flex flex-1 items-center justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                size="icon"
                :disabled="exceptionsLoading"
                :title="t('common.refresh')"
                @click="loadExceptions"
              >
                <Icon name="refresh" size="sm" :class="exceptionsLoading ? 'animate-spin' : ''" />
              </Button>
            </div>
          </div>
        </div>

        <!-- Exceptions Table -->
        <ATable
          :data="exceptions"
          :loading="exceptionsLoading"
          :pagination="false"
          :bordered="false"
          :scroll="{ x: 1110 }"
          row-key="id"
          size="small"
          data-testid="stripe-exceptions-table"
          class="stripe-admin-table min-w-0 overflow-hidden rounded-xl border border-border bg-card shadow-card"
        >
          <template #empty>
            <AEmpty :description="t('payment.admin.exceptions.empty')" />
          </template>
          <template #columns>
            <ATableColumn data-index="id" :title="t('payment.admin.exceptions.columns.id')" :width="75">
              <template #cell="{ record: item }">
                <span class="font-mono text-xs text-muted-foreground">#{{ item.id }}</span>
              </template>
            </ATableColumn>
            <ATableColumn data-index="reason" :title="t('payment.admin.exceptions.columns.reason')" :width="185">
              <template #cell="{ record: item }">
                <ATag size="small" color="red" bordered :title="item.reason">
                  {{ stripeCodeLabel('exceptions.reasons', item.reason) }}
                </ATag>
              </template>
            </ATableColumn>
            <ATableColumn data-index="order_id" :title="t('payment.admin.exceptions.columns.order')" :width="135">
              <template #cell="{ record: item }">
                <AButton
                  v-if="item.order_id"
                  type="text"
                  size="mini"
                  class="!h-auto !p-0 font-mono font-medium underline-offset-4 hover:underline"
                  @click="openLinkedOrder(item.order_id)"
                >
                  {{ t('payment.admin.disputes.openOrder', { id: item.order_id }) }}
                </AButton>
                <span v-else class="text-muted-foreground">
                  {{ t('payment.admin.disputes.unlinkedOrder') }}
                </span>
                <div v-if="item.expected_order_ref" class="mt-0.5 break-all font-mono text-[11px] text-muted-foreground">
                  {{ item.expected_order_ref }}
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="amount" :title="t('payment.admin.exceptions.columns.amount')" :width="110">
              <template #cell="{ record: item }">
                <span class="font-mono text-xs font-medium tabular-nums text-foreground">
                  {{ formatMajorAmount(item.amount, item.currency) }}
                </span>
              </template>
            </ATableColumn>
            <ATableColumn data-index="stripe_event_id" :title="t('payment.admin.exceptions.columns.identifiers')" :width="280">
              <template #cell="{ record: item }">
                <div class="space-y-0.5 break-all font-mono text-[11px] text-muted-foreground">
                  <div v-if="item.stripe_event_id">{{ t('payment.admin.exceptions.stripeEventId') }} {{ item.stripe_event_id }}</div>
                  <div v-if="item.payment_intent_id">{{ t('payment.admin.disputes.paymentIntentId') }} {{ item.payment_intent_id }}</div>
                  <div v-if="item.charge_id">{{ t('payment.admin.disputes.chargeId') }} {{ item.charge_id }}</div>
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="provider_instance_id" :title="t('payment.admin.exceptions.columns.provider')" :width="170">
              <template #cell="{ record: item }">
                <div class="flex flex-wrap items-center gap-1.5">
                  <ATag v-if="item.provider_instance_id === 0" size="small" color="orange" bordered>
                    {{ t('payment.admin.exceptions.ambiguousProviderBadge') }}
                  </ATag>
                  <span v-else class="font-mono text-foreground">#{{ item.provider_instance_id }}</span>
                  <ATag size="small" :color="item.livemode ? 'green' : 'gray'" bordered>
                    {{
                      item.livemode
                        ? t('payment.admin.exceptions.livemodeLive')
                        : t('payment.admin.exceptions.livemodeTest')
                    }}
                  </ATag>
                </div>
                <div v-if="item.stripe_account" class="mt-0.5 break-all font-mono text-[11px] text-muted-foreground">
                  {{ item.stripe_account }}
                </div>
              </template>
            </ATableColumn>
            <ATableColumn data-index="event_at" :title="t('payment.admin.exceptions.columns.eventAt')" :width="155">
              <template #cell="{ record: item }">
                <div class="text-xs tabular-nums text-muted-foreground">
                  <div v-if="item.event_at">{{ formatDateTime(item.event_at) }}</div>
                  <div class="mt-0.5 text-[11px]">{{ formatDateTime(item.created_at) }}</div>
                </div>
              </template>
            </ATableColumn>
          </template>
        </ATable>

        <Pagination
          v-if="exceptionPagination.total > 0"
          :page="exceptionPagination.page"
          :total="exceptionPagination.total"
          :page-size="exceptionPagination.page_size"
          @update:page="handleExceptionPageChange"
          @update:pageSize="handleExceptionPageSizeChange"
        />
      </template>
    </div>

    <!-- ==================== Dispute Detail & Resolve Right Drawer ==================== -->
    <ADrawer
      :visible="showDetailDialog"
      placement="right"
      width="min(640px, 100vw)"
      :title="t('payment.admin.disputes.detailTitle')"
      role="dialog"
      aria-modal="true"
      :aria-label="t('payment.admin.disputes.detailTitle')"
      :footer="false"
      :closable="!resolving"
      :mask-closable="!resolving"
      :esc-to-close="!resolving"
      :unmount-on-close="true"
      class="arco-dispute-drawer"
      @cancel="closeDisputeDetail"
    >
      <div v-if="detailLoading" class="flex items-center justify-center py-12">
        <ASpin :size="28" />
      </div>

      <div v-else-if="selectedDispute" class="space-y-5">
        <ADescriptions
          :column="{ xs: 1, sm: 2 }"
          bordered
          size="small"
        >
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.disputeId')">
            <span class="break-all font-mono text-xs font-medium text-foreground">
              {{ selectedDispute.stripe_dispute_id }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.status')">
            <ATag size="small" :color="disputeStatusTagColor(selectedDispute.status)" bordered :title="selectedDispute.status">
              {{ stripeCodeLabel('disputes.status', selectedDispute.status) }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.amount')">
            <span class="font-mono text-sm font-semibold tabular-nums text-foreground">
              {{ formatMajorAmount(selectedDispute.amount_major, selectedDispute.currency) }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.restriction')">
            <div class="flex flex-wrap items-center gap-1.5">
              <ATag size="small" :color="selectedDispute.restricted ? 'red' : 'gray'" bordered>
                {{
                  selectedDispute.restricted
                    ? t('payment.admin.disputes.restrictedBadge')
                    : t('payment.admin.disputes.unrestrictedBadge')
                }}
              </ATag>
              <span v-if="selectedDispute.restriction_override" class="text-[11px] text-muted-foreground">
                {{ t('payment.admin.disputes.overrideLabel', { value: stripeCodeLabel('disputes.overrides', selectedDispute.restriction_override) }) }}
              </span>
            </div>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.order')">
            <AButton
              v-if="selectedDispute.order_id"
              type="text"
              size="mini"
              class="!h-auto !p-0 font-mono font-medium underline-offset-4 hover:underline"
              @click="openLinkedOrder(selectedDispute.order_id)"
            >
              {{ t('payment.admin.disputes.openOrder', { id: selectedDispute.order_id }) }}
            </AButton>
            <span v-else class="text-xs text-muted-foreground">
              {{ t('payment.admin.disputes.unlinkedOrder') }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.user')">
            <span class="font-mono text-xs text-foreground">
              {{ selectedDispute.user_id ? `#${selectedDispute.user_id}` : '-' }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.chargeId')">
            <span class="break-all font-mono text-xs text-foreground">
              {{ selectedDispute.charge_id || '-' }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.paymentIntentId')">
            <span class="break-all font-mono text-xs text-foreground">
              {{ selectedDispute.payment_intent_id || '-' }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.providerInstance')">
            <span class="font-mono text-xs text-foreground">
              {{ selectedDispute.provider_instance_id ?? '-' }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.reason')">
            <span class="text-xs text-foreground" :title="selectedDispute.reason">
              {{ stripeCodeLabel('disputes.reasons', selectedDispute.reason) }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.columns.alert')">
            <div class="space-y-1">
              <ATag size="small" :color="alertStatusTagColor(selectedDispute.alert_status)" bordered>
                {{ alertStatusLabel(selectedDispute.alert_status) }}
              </ATag>
              <p v-if="selectedDispute.alert_error" class="whitespace-pre-line break-all text-xs text-destructive" :title="selectedDispute.alert_error">
                {{ alertErrorLabel(selectedDispute.alert_error) }}
              </p>
            </div>
          </ADescriptionsItem>
          <ADescriptionsItem :label="t('payment.admin.disputes.lastEventAt')">
            <span class="text-xs tabular-nums text-foreground">
              {{ selectedDispute.last_event_at ? formatDateTime(selectedDispute.last_event_at) : '-' }}
            </span>
          </ADescriptionsItem>
        </ADescriptions>

        <!-- Resolve Action Form -->
        <form
          class="space-y-3 rounded-xl border border-border bg-muted/35 p-4"
          @submit.prevent="handleResolveDispute"
        >
          <p class="text-xs font-semibold text-foreground">
            {{ t('payment.admin.disputes.resolveSectionTitle') }}
          </p>
          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label class="input-label">{{ t('payment.admin.disputes.resolveActionLabel') }}</label>
              <Select v-model="resolveForm.action" :options="resolveActionOptions" />
            </div>
            <div>
              <label class="input-label" for="dispute-resolve-reason">
                {{ t('payment.admin.disputes.resolveReasonLabel') }}
              </label>
              <ATextarea
                v-model="resolveForm.reason"
                :textarea-attrs="{ id: 'dispute-resolve-reason', 'data-testid': 'dispute-resolve-reason', required: true }"
                :auto-size="{ minRows: 2, maxRows: 5 }"
                :placeholder="t('payment.admin.disputes.resolveReasonPlaceholder')"
              />
            </div>
          </div>
          <div class="flex justify-end">
            <Button
              type="submit"
              variant="default"
              size="sm"
              data-testid="dispute-resolve-submit"
              :disabled="resolving || !detailReady || !resolveForm.reason.trim()"
            >
              {{ resolving ? t('common.submitting') : t('payment.admin.disputes.resolveSubmit') }}
            </Button>
          </div>
        </form>

        <!-- Unified Chronological Timeline (Stripe Events & Manual Actions) -->
        <div class="border-t border-border pt-4">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs font-semibold text-foreground">
              {{ t('payment.admin.disputes.eventsTitle') }} / {{ t('payment.admin.disputes.actionsHistoryTitle') }}
            </p>
            <div class="flex items-center gap-1.5">
              <ATag size="small" color="arcoblue" bordered>{{ disputeEvents.length }}</ATag>
              <ATag size="small" color="purple" bordered>{{ disputeActions.length }}</ATag>
            </div>
          </div>

          <AEmpty
            v-if="chronologicalTimeline.length === 0"
            :description="t('payment.admin.disputes.noEvents')"
          />

          <ATimeline v-else class="mt-2">
            <ATimelineItem
              v-for="entry in chronologicalTimeline"
              :key="entry.key"
              :dot-color="entry.kind === 'event' ? '#165dff' : '#722ed1'"
              :label="entry.timestamp ? formatDateTime(entry.timestamp) : '-'"
            >
              <div class="rounded-lg border border-border/80 bg-muted/20 p-3 text-xs">
                <div class="flex flex-wrap items-center gap-2">
                  <ATag size="small" :color="entry.kind === 'event' ? 'arcoblue' : 'purple'" bordered>
                    {{
                      entry.kind === 'event'
                        ? t('payment.admin.disputes.eventsTitle')
                        : t('payment.admin.disputes.actionsHistoryTitle')
                    }}
                  </ATag>
                  <span class="font-semibold text-foreground" :title="entry.code">
                    {{ entry.title }}
                  </span>
                  <span v-if="entry.subtitle" class="text-muted-foreground">
                    ({{ entry.subtitle }})
                  </span>
                </div>
                <p v-if="entry.stripeEventId" class="mt-1 break-all font-mono text-[11px] text-muted-foreground">
                  {{ entry.stripeEventId }}
                </p>
                <p v-if="entry.receivedAt" class="mt-0.5 tabular-nums text-muted-foreground">
                  {{ t('payment.admin.disputes.receivedAt', { time: formatDateTime(entry.receivedAt) }) }}
                </p>
                <p v-if="entry.reason" class="mt-1 whitespace-pre-wrap break-words text-foreground">{{ entry.reason }}</p>
                <p v-if="entry.detail" class="mt-1 break-all text-muted-foreground">{{ entry.detail }}</p>
                <p v-if="entry.operator" class="mt-1 text-[11px] text-muted-foreground">
                  {{ t('payment.admin.disputes.operator', { operator: entry.operator }) }}
                </p>
              </div>
            </ATimelineItem>
          </ATimeline>
        </div>
      </div>
    </ADrawer>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AAlert from '@arco-design/web-vue/es/alert'
import '@arco-design/web-vue/es/alert/style/css.js'
import AButton from '@arco-design/web-vue/es/button'
import '@arco-design/web-vue/es/button/style/css.js'
import ADescriptions from '@arco-design/web-vue/es/descriptions'
import '@arco-design/web-vue/es/descriptions/style/css.js'
import ADrawer from '@arco-design/web-vue/es/drawer'
import '@arco-design/web-vue/es/drawer/style/css.js'
import AEmpty from '@arco-design/web-vue/es/empty'
import '@arco-design/web-vue/es/empty/style/css.js'
import AInput from '@arco-design/web-vue/es/input'
import '@arco-design/web-vue/es/input/style/css.js'
import ASpin from '@arco-design/web-vue/es/spin'
import '@arco-design/web-vue/es/spin/style/css.js'
import ATable from '@arco-design/web-vue/es/table'
import '@arco-design/web-vue/es/table/style/css.js'
import ATabs from '@arco-design/web-vue/es/tabs'
import '@arco-design/web-vue/es/tabs/style/css.js'
import ATag from '@arco-design/web-vue/es/tag'
import '@arco-design/web-vue/es/tag/style/css.js'
import ATextarea from '@arco-design/web-vue/es/textarea'
import '@arco-design/web-vue/es/textarea/style/css.js'
import ATimeline from '@arco-design/web-vue/es/timeline'
import '@arco-design/web-vue/es/timeline/style/css.js'
import { Button } from '@/components/ui/button'
import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { adminPaymentAPI } from '@/api/admin/payment'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatOrderDateTime } from '@/components/payment/orderUtils'
import { formatPaymentAmount } from '@/components/payment/currency'
import type {
  StripeDisputeActionLog,
  StripeDisputeDetailResponse,
  StripeDisputeEvent,
  StripeDisputeRecord,
  StripeDisputeResolveAction,
  StripeExceptionReason,
  StripePaymentException
} from '@/types/payment'

const ATabPane = ATabs.TabPane
const ATableColumn = ATable.Column
const ADescriptionsItem = ADescriptions.DescriptionsItem
const ATimelineItem = ATimeline.Item

type ActiveTab = 'disputes' | 'exceptions'

interface DisputeTimelineEntry {
  key: string
  kind: 'event' | 'action'
  timestamp: string
  sortMs: number
  title: string
  code?: string
  subtitle?: string
  stripeEventId?: string
  receivedAt?: string
  reason?: string
  detail?: string
  operator?: string
}

const EXCEPTION_REASONS: StripeExceptionReason[] = [
  'unmatched_payment_intent',
  'unsupported_stripe_account',
  'ambiguous_provider',
  'order_reference_mismatch',
  'currency_mismatch',
  'amount_mismatch',
  'charge_mismatch',
  'payment_after_expiry'
]

const DISPUTE_STATUSES = [
  'needs_response',
  'under_review',
  'appeal_needs_response',
  'appeal_under_review',
  'lost',
  'won',
  'prevented',
  'warning_needs_response',
  'warning_under_review',
  'warning_closed'
] as const

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()

const activeTab = ref<ActiveTab>(route.query.tab === 'exceptions' ? 'exceptions' : 'disputes')

// Disputes state
const disputesLoading = ref(false)
const disputes = ref<StripeDisputeRecord[]>([])
const disputeFilters = reactive({
  status: '',
  match_status: '',
  restricted: ''
})
const disputePagination = reactive({ page: 1, page_size: 20, total: 0 })

// Dispute detail & resolve drawer
const showDetailDialog = ref(false)
const detailLoading = ref(false)
const detailReady = ref(false)
let detailRequest = 0
const selectedDispute = ref<StripeDisputeRecord | null>(null)
const disputeEvents = ref<StripeDisputeEvent[]>([])
const disputeActions = ref<StripeDisputeActionLog[]>([])
const resolving = ref(false)
const resolveForm = reactive<{ action: StripeDisputeResolveAction; reason: string }>({
  action: 'release',
  reason: ''
})

// Exceptions state
const exceptionsLoading = ref(false)
const exceptions = ref<StripePaymentException[]>([])
const exceptionFilters = reactive({
  reason: '',
  order_id: ''
})
const exceptionPagination = reactive({ page: 1, page_size: 20, total: 0 })

const disputeStatusOptions = computed(() => [
  { value: '', label: t('payment.admin.disputes.allStatuses') },
  ...DISPUTE_STATUSES.map((status) => ({ value: status, label: stripeCodeLabel('disputes.status', status) }))
])

const matchStatusOptions = computed(() => [
  { value: '', label: t('payment.admin.disputes.allMatchStatuses') },
  { value: 'matched', label: t('payment.admin.disputes.matchStatus.matched') },
  { value: 'unmatched', label: t('payment.admin.disputes.matchStatus.unmatched') }
])

const restrictedOptions = computed(() => [
  { value: '', label: t('payment.admin.disputes.allRestrictions') },
  { value: 'true', label: t('payment.admin.disputes.restrictedOnly') },
  { value: 'false', label: t('payment.admin.disputes.unrestrictedOnly') }
])

const resolveActionOptions = computed(() => [
  { value: 'release', label: t('payment.admin.disputes.actions.release') },
  { value: 'restrict', label: t('payment.admin.disputes.actions.restrict') },
  { value: 'retry_alert', label: t('payment.admin.disputes.actions.retry_alert') },
  { value: 'rematch', label: t('payment.admin.disputes.actions.rematch') }
])

const exceptionReasonOptions = computed(() => [
  { value: '', label: t('payment.admin.exceptions.allReasons') },
  ...EXCEPTION_REASONS.map((reason) => ({
    value: reason,
    label: stripeCodeLabel('exceptions.reasons', reason)
  }))
])

const chronologicalTimeline = computed<DisputeTimelineEntry[]>(() => {
  const parseTs = (value?: string) => {
    if (!value) return 0
    const ms = Date.parse(value)
    return Number.isFinite(ms) ? ms : 0
  }

  const eventEntries: DisputeTimelineEntry[] = disputeEvents.value.map((evt, idx) => {
    const timestamp = evt.event_at || evt.created_at || ''
    return {
      key: `evt-${evt.id ?? evt.stripe_event_id ?? idx}`,
      kind: 'event',
      timestamp,
      sortMs: parseTs(timestamp),
      title: evt.event_type
        ? stripeCodeLabel('disputes.eventTypes', evt.event_type, evt.event_type.replace(/\./g, '_'))
        : evt.status ? stripeCodeLabel('disputes.status', evt.status) : evt.stripe_event_id || '-',
      code: evt.event_type || evt.status || undefined,
      subtitle: evt.status && evt.event_type ? stripeCodeLabel('disputes.status', evt.status) : undefined,
      stripeEventId: evt.stripe_event_id || undefined,
      receivedAt: evt.received_at || undefined,
      detail: evt.detail || undefined
    }
  })

  const actionEntries: DisputeTimelineEntry[] = disputeActions.value.map((act, idx) => {
    const timestamp = act.created_at || ''
    let subtitle: string | undefined
    if (typeof act.restricted_before === 'boolean' && typeof act.restricted_after === 'boolean') {
      const before = t(
        act.restricted_before
          ? 'payment.admin.disputes.restrictedBadge'
          : 'payment.admin.disputes.unrestrictedBadge'
      )
      const after = t(
        act.restricted_after
          ? 'payment.admin.disputes.restrictedBadge'
          : 'payment.admin.disputes.unrestrictedBadge'
      )
      subtitle = `${before} → ${after}`
    }
    const operator = act.operator || (act.actor_id ?? act.admin_user_id ? `#${act.actor_id ?? act.admin_user_id}` : undefined)
    return {
      key: `act-${act.id ?? idx}`,
      kind: 'action',
      timestamp,
      sortMs: parseTs(timestamp),
      title: stripeCodeLabel('disputes.actions', act.action),
      code: act.action,
      subtitle,
      reason: act.reason || undefined,
      operator
    }
  })

  return [...eventEntries, ...actionEntries].sort((a, b) => a.sortMs - b.sortMs)
})

function formatDateTime(value: string): string {
  return value ? formatOrderDateTime(value) : '-'
}

function formatMajorAmount(amount: number, currency: string): string {
  return `${formatPaymentAmount(amount, currency, locale.value)} ${currency.toUpperCase()}`.trim()
}

function disputeStatusTagColor(status: string): string {
  if (status === 'needs_response' || status === 'appeal_needs_response' || status === 'lost') return 'red'
  if (status === 'under_review' || status === 'appeal_under_review' || status.startsWith('warning_')) return 'orange'
  if (status === 'won' || status === 'prevented') return 'green'
  return 'gray'
}

function alertStatusTagColor(status: string): string {
  if (status === 'sent') return 'green'
  if (status === 'failed') return 'red'
  return 'gray'
}

function alertStatusLabel(status: string): string {
  return stripeCodeLabel('disputes.alertStatus', status)
}

function alertErrorLabel(error: string): string {
  return error.split('\n').map((line) => {
    const key = line.toLowerCase().replace(/ /g, '_')
    return stripeCodeLabel('disputes.alertErrors', line, key)
  }).join('\n')
}

function stripeCodeLabel(group: string, code: string, key = code): string {
  if (!code) return '-'
  const messageKey = `payment.admin.${group}.${key}`
  const label = t(messageKey)
  return label === messageKey ? code : label
}

function switchTab(tab: ActiveTab) {
  activeTab.value = tab
  void router.replace({ query: { ...route.query, tab } })
  if (tab === 'disputes') {
    void loadDisputes()
  } else {
    void loadExceptions()
  }
}

async function loadDisputes() {
  disputesLoading.value = true
  try {
    const res = await adminPaymentAPI.getDisputes({
      page: disputePagination.page,
      page_size: disputePagination.page_size,
      status: disputeFilters.status || undefined,
      match_status: disputeFilters.match_status || undefined,
      restricted: disputeFilters.restricted || undefined
    })
    disputes.value = res.data.items || []
    disputePagination.total = res.data.total || 0
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    disputesLoading.value = false
  }
}

function onDisputeFilterChange() {
  disputePagination.page = 1
  void loadDisputes()
}

function handleDisputePageChange(page: number) {
  disputePagination.page = page
  void loadDisputes()
}

function handleDisputePageSizeChange(size: number) {
  disputePagination.page_size = size
  disputePagination.page = 1
  void loadDisputes()
}

function applyDisputeDetailPayload(payload: StripeDisputeDetailResponse, fallback: StripeDisputeRecord) {
  const record = payload.dispute ?? ({
    ...fallback,
    ...payload
  } as StripeDisputeRecord)
  selectedDispute.value = record
  disputeEvents.value = Array.isArray(payload.events) ? payload.events : []
  disputeActions.value = Array.isArray(payload.actions) ? payload.actions : []
}

async function openDisputeDetail(row: StripeDisputeRecord) {
  const request = ++detailRequest
  selectedDispute.value = row
  disputeEvents.value = []
  disputeActions.value = []
  resolveForm.action = row.restricted ? 'release' : 'rematch'
  resolveForm.reason = ''
  showDetailDialog.value = true
  detailLoading.value = true
  detailReady.value = false
  try {
    const res = await adminPaymentAPI.getDispute(row.id)
    if (request !== detailRequest) return
    applyDisputeDetailPayload(res.data, row)
    detailReady.value = true
  } catch (err: unknown) {
    if (request === detailRequest) {
      appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
    }
  } finally {
    if (request === detailRequest) detailLoading.value = false
  }
}

function closeDisputeDetail() {
  if (resolving.value) return
  detailRequest++
  showDetailDialog.value = false
}

async function handleResolveDispute() {
  if (!selectedDispute.value || !detailReady.value || resolving.value) return
  const reason = resolveForm.reason.trim()
  if (!reason) return

  resolving.value = true
  const current = selectedDispute.value
  try {
    const res = await adminPaymentAPI.resolveDispute(current.id, {
      action: resolveForm.action,
      reason
    })
    appStore.showSuccess(t('payment.admin.disputes.resolveSuccess'))
    resolveForm.reason = ''
    applyDisputeDetailPayload(res.data, current)
    void loadDisputes()
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    resolving.value = false
  }
}

async function loadExceptions() {
  exceptionsLoading.value = true
  try {
    const orderIdText = exceptionFilters.order_id.trim()
    const res = await adminPaymentAPI.getPaymentExceptions({
      page: exceptionPagination.page,
      page_size: exceptionPagination.page_size,
      reason: exceptionFilters.reason || undefined,
      order_id: orderIdText || undefined
    })
    exceptions.value = res.data.items || []
    exceptionPagination.total = res.data.total || 0
  } catch (err: unknown) {
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    exceptionsLoading.value = false
  }
}

function onExceptionFilterChange() {
  exceptionPagination.page = 1
  void loadExceptions()
}

function handleExceptionPageChange(page: number) {
  exceptionPagination.page = page
  void loadExceptions()
}

function handleExceptionPageSizeChange(size: number) {
  exceptionPagination.page_size = size
  exceptionPagination.page = 1
  void loadExceptions()
}

function openLinkedOrder(orderId: number) {
  void router.push({ path: '/admin/orders', query: { order_id: String(orderId) } })
}

onMounted(() => {
  if (activeTab.value === 'exceptions') {
    void loadExceptions()
  } else {
    void loadDisputes()
  }
})
</script>

<style scoped>
.stripe-admin-table :deep(.arco-table-td) {
  vertical-align: top;
}
</style>
