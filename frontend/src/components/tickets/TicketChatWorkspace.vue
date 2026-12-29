<template>
  <section
    class="ticket-chat-workspace flex h-[calc(100dvh-132px)] min-h-[480px] flex-col overflow-hidden rounded-2xl border border-[var(--ui-border)] bg-[var(--ui-bg)] shadow-sm md:grid md:h-[calc(100dvh-116px)] md:min-h-[520px] md:grid-cols-[336px_minmax(0,1fr)] lg:grid-cols-[364px_minmax(0,1fr)]"
    data-testid="ticket-chat-workspace"
  >
    <!-- Left Pane: Ticket List (Full width on mobile when no ticket is open) -->
    <aside
      :class="[
        'min-h-0 flex-col border-[var(--ui-border)] bg-[var(--ui-bg)] md:flex md:border-r',
        activeTicket ? 'hidden' : 'flex flex-1',
      ]"
      data-testid="ticket-list-pane"
    >
      <!-- Filter & action toolbar -->
      <div class="shrink-0 space-y-2.5 border-b border-[var(--ui-border)] p-3">
        <div class="flex items-center gap-2">
          <Select
            :model-value="statusFilter"
            :options="statusFilterOptions"
            :placeholder="t('tickets.filters.allStatuses')"
            :aria-label="t('tickets.filters.statusLabel')"
            :data-testid="mode === 'admin' ? 'admin-tickets-status-filter' : 'tickets-status-filter'"
            class="min-w-0 flex-1"
            @update:model-value="handleStatusSelect"
            @change="handleStatusChange"
          />

          <UButton
            color="neutral" variant="outline"
            class="shrink-0"
            :loading="listLoading"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            :data-testid="mode === 'admin' ? 'admin-tickets-refresh-btn' : 'tickets-refresh-btn'"
            @click="$emit('refresh')"
          >
            <template #leading>
              <Icon name="refresh" size="sm" :class="listLoading ? 'animate-spin' : ''" />
            </template>
          </UButton>
        </div>

        <UButton
          v-if="mode === 'user'"
          color="primary"
          block
          data-testid="tickets-create-btn"
          @click="$emit('create')"
        >
          <template #leading>
            <Icon name="plus" size="sm" />
          </template>
          {{ t('tickets.createNew') }}
        </UButton>

        <slot v-if="mode === 'admin'" name="admin-actions" />

        <UAlert variant="subtle"
          v-if="listError"
          color="error"
          :data-testid="mode === 'admin' ? 'admin-tickets-list-error' : 'tickets-list-error'"
        ><template #description>
          {{ listError }}
        </template></UAlert>
      </div>

      <!-- Ticket items list -->
      <div
        class="min-h-0 flex-1 overflow-y-auto p-2"
        role="list"
        data-testid="ticket-list-scroll"
      >
        <div
          v-if="listLoading && tickets.length === 0"
          class="flex h-full min-h-[200px] items-center justify-center"
        >
          <UIcon name="i-kubai-loader-circle" class="size-5 animate-spin" role="status" :aria-label="t('common.loading')" />
        </div>

        <div
          v-else-if="tickets.length === 0"
          class="flex h-full min-h-[220px] flex-col items-center justify-center px-4 text-center"
        >
          <p class="text-center text-sm text-muted">{{ mode === 'admin' ? t('tickets.adminEmpty') : t('tickets.empty') }}</p>
          <UButton
            v-if="mode === 'user'"
            color="primary"
            size="sm"
            class="mt-3"
            @click="$emit('create')"
          >
            {{ t('tickets.createNew') }}
          </UButton>
        </div>

        <div v-else class="space-y-1.5">
          <button
            v-for="row in tickets"
            :key="row.id"
            type="button"
            role="listitem"
            :disabled="submitting || closing || handingOff"
            :aria-current="activeTicket?.id === row.id ? 'true' : undefined"
            :data-testid="mode === 'admin' ? `admin-ticket-open-${row.id}` : `ticket-row-open-${row.id}`"
            :class="[
              'group flex w-full flex-col gap-1.5 rounded-xl border px-3 py-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[rgb(var(--primary-6))] disabled:cursor-not-allowed disabled:opacity-60',
              activeTicket?.id === row.id
                ? 'border-[rgba(var(--primary-6),0.36)] bg-[rgba(var(--primary-6),0.08)]'
                : 'border-transparent bg-transparent hover:border-[var(--ui-border)] hover:bg-[var(--ui-bg-muted)]',
            ]"
            @click="$emit('select-ticket', row)"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-1.5">
                <span class="shrink-0 font-mono text-xs text-[var(--ui-text-muted)]">
                  #{{ row.id }}
                </span>
                <span
                  v-if="mode === 'admin'"
                  class="shrink-0 rounded bg-[var(--ui-bg-muted)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--ui-text)] ring-1 ring-[var(--ui-border)]"
                  :data-testid="`admin-ticket-user-${row.id}`"
                >
                  #{{ row.user_id }}
                </span>
              </div>

              <span
                v-if="row.ai_state && row.ai_state !== 'off'"
                class="ml-auto truncate text-xs font-medium text-[rgb(var(--primary-6))]"
              >
                {{ t(`tickets.ai.${row.ai_state}`) }}
              </span>
              <UBadge variant="subtle"
                :color="statusTagColor(row.status)"
                size="sm"
                class="shrink-0"
                :data-testid="mode === 'admin' ? `admin-ticket-status-${row.id}` : `ticket-row-status-${row.id}`"
              >
                {{ t(`tickets.status.${row.status}`) }}
              </UBadge>
            </div>

            <p
              class="line-clamp-2 break-words text-sm font-medium leading-snug text-[var(--ui-text-highlighted)]"
              :data-testid="mode === 'admin' ? `admin-ticket-subject-${row.id}` : `ticket-row-subject-${row.id}`"
            >
              <UBadge variant="subtle" v-if="mode === 'admin' && row.ai_route" :color="routeColors[row.ai_route]" size="sm" class="mr-1">
                {{ t(`tickets.routing.${row.ai_route}`) }}
              </UBadge>
              {{ row.subject }}
            </p>

            <div class="flex items-center justify-between gap-2 text-[11px] text-[var(--ui-text-muted)]">
              <code
                v-if="row.request_id"
                class="min-w-0 max-w-[165px] truncate rounded bg-[var(--ui-bg-muted)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--ui-text)]"
                :title="row.request_id"
              >{{ row.request_id }}</code>
              <span v-else class="truncate"></span>

              <time class="shrink-0 tabular-nums">{{ formatDateTime(row.updated_at) }}</time>
            </div>
          </button>
        </div>
      </div>

      <!-- Compact pagination footer -->
      <div
        v-if="total > 0"
        class="flex shrink-0 items-center justify-between gap-2 border-t border-[var(--ui-border)] bg-[var(--ui-bg)] px-3 py-2 text-xs text-[var(--ui-text)]"
        data-testid="tickets-pagination"
      >
        <span class="truncate tabular-nums text-[var(--ui-text-muted)]">
          {{ t('tickets.totalCount', { total }) }}
        </span>
        <div class="flex shrink-0 items-center gap-1.5">
          <UButton
            color="neutral" variant="outline"
            size="xs"
            :disabled="page <= 1 || listLoading"
            :aria-label="t('pagination.previous')"
            data-testid="tickets-page-prev"
            @click="$emit('update:page', page - 1)"
          >
            <ChevronLeft :size="14" aria-hidden="true" />
          </UButton>
          <span class="min-w-[44px] text-center tabular-nums">
            {{ page }} / {{ totalPages }}
          </span>
          <UButton
            color="neutral" variant="outline"
            size="xs"
            :disabled="page >= totalPages || listLoading"
            :aria-label="t('pagination.next')"
            data-testid="tickets-page-next"
            @click="$emit('update:page', page + 1)"
          >
            <ChevronRight :size="14" aria-hidden="true" />
          </UButton>
        </div>
      </div>
    </aside>

    <!-- Right Pane: Inline Chat Conversation (Full width on mobile when a ticket is open) -->
    <main
      :class="[
        'min-h-0 min-w-0 flex-col bg-[var(--ui-bg)] md:flex',
        activeTicket ? 'flex flex-1' : 'hidden',
      ]"
      data-testid="ticket-chat-pane"
    >
      <!-- Empty state when no ticket is selected -->
      <div
        v-if="!activeTicket"
        class="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center"
        data-testid="ticket-chat-empty"
      >
        <div
          class="flex h-12 w-12 items-center justify-center rounded-2xl bg-[rgba(var(--primary-6),0.09)] text-[rgb(var(--primary-6))]"
        >
          <MessageSquare :size="24" aria-hidden="true" />
        </div>
        <div class="max-w-sm space-y-1">
          <h2 class="text-base font-semibold text-[var(--ui-text-highlighted)]">
            {{ t('tickets.selectPrompt') }}
          </h2>
          <p class="text-sm text-[var(--ui-text-muted)]">
            {{ mode === 'admin' ? t('tickets.adminSelectPromptDesc') : t('tickets.selectPromptDesc') }}
          </p>
        </div>
        <UButton
          v-if="mode === 'user'"
          color="primary"
          size="sm"
          class="mt-1"
          @click="$emit('create')"
        >
          <template #leading>
            <Icon name="plus" size="sm" />
          </template>
          {{ t('tickets.createNew') }}
        </UButton>
      </div>

      <!-- Active conversation -->
      <template v-else>
        <!-- Sticky Chat Header -->
        <header
          class="shrink-0 space-y-2 border-b border-[var(--ui-border)] bg-[var(--ui-bg)] px-3 py-3 sm:px-4"
          data-testid="ticket-detail-meta"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2">
              <UButton
                color="neutral" variant="ghost"
                size="sm"
                class="!px-1.5 md:!hidden"
                :disabled="submitting || closing || handingOff"
                :aria-label="t('tickets.backToList')"
                data-testid="ticket-chat-back-btn"
                @click="$emit('back')"
              >
                <template #leading>
                  <ArrowLeft :size="16" aria-hidden="true" />
                </template>
                <span>{{ t('tickets.backToList') }}</span>
              </UButton>

              <span class="shrink-0 font-mono text-xs font-medium text-[var(--ui-text-muted)]">
                {{ t('tickets.detailTitle', { id: activeTicket.id }) }}
              </span>

              <UBadge variant="subtle"
                :color="statusTagColor(activeTicket.status)"
                size="sm"
                class="shrink-0"
                data-testid="ticket-detail-status"
              >
                {{ t(`tickets.status.${activeTicket.status}`) }}
              </UBadge>
            </div>

            <!-- Close ticket controls -->
            <div
              v-if="canAct && !detailLoading && activeTicket.status !== 'closed'"
              class="flex flex-wrap items-center gap-1.5"
            >
              <template v-if="confirmingClose">
                <span class="text-xs text-[var(--ui-text-muted)]">
                  {{ t('tickets.closeConfirmPrompt') }}
                </span>
                <UButton
                  color="error"
                  size="xs"
                  :loading="closing"
                  :disabled="submitting || handingOff"
                  data-testid="ticket-confirm-close-btn"
                  @click="confirmCloseTicket"
                >
                  {{ t('tickets.confirmClose') }}
                </UButton>
                <UButton
                  color="neutral" variant="outline"
                  size="xs"
                  :disabled="closing || handingOff"
                  data-testid="ticket-cancel-close-btn"
                  @click="confirmingClose = false"
                >
                  {{ t('common.cancel') }}
                </UButton>
              </template>
              <UButton
                v-else
                variant="outline"
                color="error"
                size="xs"
                :disabled="submitting || closing || handingOff"
                data-testid="ticket-close-btn"
                @click="confirmingClose = true"
              >
                {{ t('tickets.closeTicket') }}
              </UButton>
            </div>
          </div>

          <h2
            class="break-words text-base font-semibold leading-snug text-[var(--ui-text-highlighted)]"
            data-testid="ticket-detail-subject"
          >
            <UBadge variant="subtle" v-if="mode === 'admin' && activeTicket.ai_route" :color="routeColors[activeTicket.ai_route]" size="sm" class="mr-1">
              {{ t(`tickets.routing.${activeTicket.ai_route}`) }}
            </UBadge>
            {{ activeTicket.subject }}
          </h2>

          <dl class="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-[var(--ui-text-muted)]">
            <div v-if="mode === 'admin'" class="flex items-center gap-1">
              <dt>{{ t('tickets.fields.userId') }}:</dt>
              <dd class="font-mono font-medium text-[var(--ui-text-highlighted)]" data-testid="ticket-detail-user-id">
                #{{ activeTicket.user_id }}
              </dd>
            </div>

            <div class="flex items-center gap-1">
              <dt>{{ t('tickets.fields.createdAt') }}:</dt>
              <dd class="tabular-nums text-[var(--ui-text)]">
                {{ formatDateTime(activeTicket.created_at) }}
              </dd>
            </div>

            <div class="flex items-center gap-1">
              <dt>{{ t('tickets.fields.updatedAt') }}:</dt>
              <dd class="tabular-nums text-[var(--ui-text)]">
                {{ formatDateTime(activeTicket.updated_at) }}
              </dd>
            </div>

            <div v-if="activeTicket.request_id" class="flex min-w-0 items-center gap-1.5">
              <dt class="shrink-0">{{ t('tickets.fields.requestId') }}:</dt>
              <dd class="flex min-w-0 items-center gap-1">
                <code
                  class="max-w-[180px] truncate rounded bg-[var(--ui-bg-muted)] px-1.5 py-0.5 font-mono text-xs text-[var(--ui-text-highlighted)] ring-1 ring-[var(--ui-border)] sm:max-w-[260px]"
                  :title="activeTicket.request_id"
                  data-testid="ticket-detail-request-id"
                >{{ activeTicket.request_id }}</code>
                <UButton color="neutral" variant="ghost" size="xs" class="shrink-0 !px-1" @click="copyRequestId">
                  {{ copied ? t('common.copied') : t('common.copy') }}
                </UButton>
              </dd>
            </div>
          </dl>
          <div
            v-if="canAct && activeTicket.status !== 'closed' && (routingPending || (activeTicket.ai_state && activeTicket.ai_state !== 'off'))"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--ui-bg-muted)] px-2.5 py-1.5 text-xs"
            data-testid="ticket-ai-status"
          >
            <span role="status" class="flex items-center gap-1.5 text-[var(--ui-text)]">
              <UIcon v-if="routingPending || activeTicket.ai_state === 'pending'" name="i-kubai-loader-circle" class="size-4 animate-spin" />
              <Headphones v-else-if="activeTicket.ai_state === 'human'" :size="15" aria-hidden="true" />
              <Bot v-else :size="15" aria-hidden="true" />
              {{ t(routingPending && activeTicket.ai_state !== 'pending' ? 'tickets.routing.pending' : `tickets.ai.${activeTicket.ai_state}`) }}
            </span>
            <UButton
              v-if="activeTicket.ai_state !== 'human'"
              color="neutral" variant="ghost"
              size="xs"
              :disabled="submitting || closing || handingOff"
              :loading="handingOff"
              data-testid="ticket-ai-handoff"
              @click="$emit('handoff')"
            >
              {{ t(mode === 'admin' ? 'tickets.ai.takeOver' : 'tickets.ai.handoff') }}
            </UButton>
          </div>
        </header>

        <!-- Error alert -->
        <div v-if="detailError" class="shrink-0 px-3 pt-3 sm:px-4">
          <UAlert variant="subtle" color="error" data-testid="ticket-detail-error"><template #description>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="break-words">{{ detailError }}</span>
              <UButton
                v-if="canRetryReply"
                variant="ghost"
                size="xs"
                color="error"
                :loading="submitting"
                data-testid="ticket-reply-retry-btn"
                @click="submitReply"
              >
                {{ t('tickets.retrySend') }}
              </UButton>
            </div>
          </template></UAlert>
        </div>

        <!-- Scrollable message stream -->
        <div class="relative flex min-h-0 flex-1 flex-col">
          <section
            ref="messageListRef"
            class="min-h-0 flex-1 space-y-4 overflow-y-auto px-3 py-4 sm:px-5"
            data-testid="ticket-message-list"
            @scroll="handleMessageListScroll"
          >
            <div
              v-if="detailLoading && messages.length === 0"
              class="flex h-full min-h-[180px] items-center justify-center"
            >
              <UIcon name="i-kubai-loader-circle" class="size-5 animate-spin" role="status" :aria-label="t('common.loading')" />
            </div>

            <div
              v-else-if="messages.length === 0"
              class="flex h-full min-h-[180px] items-center justify-center"
            >
              <p class="text-center text-sm text-muted">{{ t('tickets.noMessages') }}</p>
            </div>

            <article
              v-for="msg in messages"
              :key="msg.id"
              :data-testid="`ticket-message-${msg.id}`"
              :data-sender="isSelfMessage(msg) ? 'self' : 'other'"
              :data-role="msg.role"
              :class="[
                'flex flex-col gap-1',
                isSelfMessage(msg) ? 'items-end' : 'items-start',
              ]"
            >
              <div
                :class="[
                  'flex flex-wrap items-center gap-2 px-1 text-xs',
                  isSelfMessage(msg) ? 'flex-row-reverse' : 'flex-row',
                ]"
              >
                <span v-if="msg.role === 'ai'" class="inline-flex items-center gap-1 font-medium text-[rgb(var(--primary-6))]">
                  <Bot :size="15" aria-hidden="true" /> {{ t('tickets.ai.name') }}
                </span>
                <span v-else class="font-medium text-[var(--ui-text)]">
                  {{ senderDisplayLabel(msg) }}
                </span>
                <time class="tabular-nums text-[var(--ui-text-muted)]">
                  {{ formatDateTime(msg.created_at) }}
                </time>
              </div>

              <div
                :class="[
                  'max-w-[92%] space-y-2.5 border px-3.5 py-2.5 sm:max-w-[80%]',
                  isSelfMessage(msg)
                    ? 'rounded-2xl rounded-br-sm border-[rgba(var(--primary-6),0.26)] bg-[rgba(var(--primary-6),0.09)]'
                    : msg.role === 'ai'
                      ? 'rounded-2xl rounded-bl-sm border-[rgba(var(--primary-6),0.24)] bg-[rgba(var(--primary-6),0.05)]'
                      : 'rounded-2xl rounded-bl-sm border-[var(--ui-border)] bg-[var(--ui-bg-muted)]',
                ]"
              >
                <!-- Pure plain-text rendering only (never v-html); preserves multiline error/stack indentation -->
                <p
                  v-if="msg.body"
                  class="whitespace-pre-wrap break-words text-sm leading-relaxed text-[var(--ui-text-highlighted)] [overflow-wrap:anywhere] [tab-size:2]"
                  data-testid="ticket-message-body"
                >{{ msg.body }}</p>

                <!-- Authenticated Blob image attachments -->
                <div
                  v-if="msg.attachments && msg.attachments.length > 0"
                  class="flex flex-wrap gap-2"
                  data-testid="ticket-message-attachments"
                >
                  <template v-for="att in msg.attachments" :key="att.id">
                    <div
                      v-if="getAttachmentEntry(att.id)?.status === 'error'"
                      class="flex h-24 w-32 flex-col items-center justify-center gap-1.5 rounded-xl border border-[var(--ui-border)] bg-[var(--ui-bg)] p-2 text-center"
                      :data-testid="`ticket-attachment-error-${att.id}`"
                    >
                      <span class="text-[11px] text-[var(--ui-text-muted)]">
                        {{ t('tickets.imageLoadFailed') }}
                      </span>
                      <UButton
                        color="neutral" variant="outline"
                        size="xs"
                        :data-testid="`ticket-attachment-retry-${att.id}`"
                        @click="retryAttachment(att.id)"
                      >
                        {{ t('tickets.retryLoadImage') }}
                      </UButton>
                    </div>

                    <button
                      v-else-if="getAttachmentEntry(att.id)?.status === 'loaded' && getAttachmentEntry(att.id)?.url"
                      type="button"
                      class="group relative overflow-hidden rounded-xl border border-[var(--ui-border)] bg-[var(--ui-bg)] transition-transform hover:opacity-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[rgb(var(--primary-6))]"
                      :aria-label="t('tickets.viewFullImage', { name: att.file_name })"
                      :title="att.file_name"
                      :data-testid="`ticket-attachment-${att.id}`"
                      @click="openMessageAttachmentPreview(msg, att.id)"
                    >
                      <img
                        :src="getAttachmentEntry(att.id)!.url!"
                        :alt="att.file_name"
                        class="block max-h-44 min-h-[64px] min-w-[64px] max-w-[220px] object-contain sm:max-w-[260px]"
                      />
                    </button>

                    <div
                      v-else
                      class="flex h-24 w-28 items-center justify-center rounded-xl border border-[var(--ui-border)] bg-[var(--ui-bg)]"
                      :aria-label="t('tickets.imageLoading')"
                      :data-testid="`ticket-attachment-loading-${att.id}`"
                    >
                      <UIcon name="i-kubai-loader-circle" class="size-5 animate-spin" role="status" :aria-label="t('common.loading')" />
                    </div>
                  </template>
                </div>
              </div>
            </article>
          </section>

          <!-- Jump to latest pill when user scrolled up and new messages arrived -->
          <div
            v-if="hasUnreadBelow"
            class="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center"
          >
            <UButton
              color="primary"
              size="xs"
              shape="round"
              class="pointer-events-auto shadow-md"
              data-testid="ticket-scroll-to-bottom-btn"
              @click="scrollToBottom(true)"
            >
              <template #leading>
                <ArrowDown :size="13" aria-hidden="true" />
              </template>
              {{ t('tickets.jumpToLatest') }}
            </UButton>
          </div>
        </div>

        <!-- Fixed Bottom Composer -->
        <footer
          class="shrink-0 border-t border-[var(--ui-border)] bg-[var(--ui-bg)] px-3 py-3 sm:px-4"
          data-testid="ticket-composer-bar"
        >
          <UAlert variant="subtle"
            v-if="activeTicket.status === 'closed'"
            color="info"
            data-testid="ticket-closed-notice"
          ><template #description>
            {{ t('tickets.closedReadOnly') }}
          </template></UAlert>

          <div
            v-else-if="canAct && !detailLoading"
            class="space-y-2.5"
            data-testid="ticket-reply-composer"
          >
            <p
              v-if="mode === 'user' && activeTicket.status === 'answered'"
              class="text-xs text-[var(--ui-text-muted)]"
            >
              {{ t(activeTicket.ai_state === 'replied' ? 'tickets.ai.followUp' : 'tickets.replyReopensHint') }}
            </p>

            <!-- Pending uploaded/pasted image thumbnails -->
            <TicketPendingImageList
              :items="imageDraft.items.value"
              :disabled="submitting || closing || handingOff"
              test-id-prefix="ticket-reply"
              @remove="imageDraft.remove"
              @preview="openPendingImagePreview"
            />

            <p
              v-if="imageDraft.error.value"
              class="text-xs text-destructive"
              data-testid="ticket-reply-image-error"
            >
              {{ imageDraft.error.value }}
            </p>

            <!-- Composer textarea with Enter/Shift+Enter, IME guard, and image/error paste -->
            <div
              data-testid="ticket-reply-input"
              @keydown="handleComposerKeydown"
              @paste="handleComposerPaste"
              @compositionstart="handleCompositionStart"
              @compositionend="handleCompositionEnd"
            >
              <UTextarea class="w-full"
                v-model="replyDraft"
                v-bind="{
                  'aria-label': t('tickets.fields.body'),
                  enterkeyhint: 'send',
                }"
                :placeholder="mode === 'admin' ? t('tickets.adminReplyPlaceholder') : t('tickets.replyPlaceholder')"
                :maxlength="TICKET_LIMITS.bodyMax"
                autoresize :rows="2" :maxrows="6"
                :disabled="submitting || closing || handingOff"
              />
              <p class="mt-1 text-right text-xs text-muted">{{ replyDraft.length }} / {{ TICKET_LIMITS.bodyMax }}</p>
            </div>

            <p
              v-if="replyValidationError"
              class="text-xs text-destructive"
              data-testid="ticket-reply-validation"
            >
              {{ replyValidationError }}
            </p>

            <!-- Composer action bar -->
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2">
                <input
                  ref="fileInputRef"
                  type="file"
                  :accept="TICKET_IMAGE_ACCEPT"
                  multiple
                  class="sr-only"
                  tabindex="-1"
                  :disabled="submitting || closing || handingOff || imageDraft.isFull.value"
                  data-testid="ticket-reply-file-input"
                  @change="handleFileInputChange"
                />

                <UButton
                  color="neutral" variant="outline"
                  size="sm"
                  class="min-h-[34px] shrink-0"
                  :disabled="submitting || closing || handingOff || imageDraft.isFull.value"
                  :aria-label="t('tickets.attachImagesAria', { max: TICKET_LIMITS.maxImages })"
                  data-testid="ticket-reply-upload-btn"
                  @click="triggerFilePicker"
                >
                  <template #leading>
                    <ImagePlus :size="15" aria-hidden="true" />
                  </template>
                  <span>{{ t('tickets.attachImages') }}</span>
                  <span
                    v-if="imageDraft.count.value > 0"
                    class="ml-1 tabular-nums text-[var(--ui-text-muted)]"
                  >
                    ({{ imageDraft.count.value }}/{{ TICKET_LIMITS.maxImages }})
                  </span>
                </UButton>

                <span class="hidden truncate text-xs text-[var(--ui-text-muted)] lg:inline">
                  {{ t('tickets.composerHint') }}
                </span>
              </div>

              <UButton
                color="primary"
                size="sm"
                class="min-h-[34px] shrink-0 px-4"
                :loading="submitting"
                :disabled="closing || handingOff"
                data-testid="ticket-reply-submit-btn"
                @click="submitReply"
              >
                <template #leading>
                  <Send :size="14" aria-hidden="true" />
                </template>
                {{ mode === 'admin' ? t('tickets.sendStaffReply') : t('tickets.sendReply') }}
              </UButton>
            </div>
          </div>
        </footer>
      </template>
    </main>

    <!-- Full-size image lightbox modal -->
    <TicketImagePreviewModal
      v-model:visible="previewVisible"
      :items="previewItems"
      :initial-index="previewIndex"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowDown,
  ArrowLeft,
  Bot,
  Headphones,
  ChevronLeft,
  ChevronRight,
  ImagePlus,
  MessageSquare,
  Send,
} from '@/components/icons/siteGlyphs'
import {
  TICKET_IMAGE_ACCEPT,
  TICKET_LIMITS,
  type SupportTicket,
  type SupportTicketAttachment,
  type SupportTicketMessage,
  type SupportTicketStatus,
  type TicketReplyPayload,
} from '@/api/supportTickets'
import Select from '@/components/common/Select.vue'
import { Icon } from '@/components/icons'
import TicketImagePreviewModal, {
  type TicketPreviewImageItem,
} from '@/components/tickets/TicketImagePreviewModal.vue'
import TicketPendingImageList from '@/components/tickets/TicketPendingImageList.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useTicketAttachmentBlobs } from '@/composables/useTicketAttachmentBlobs'
import { useTicketImageDraft } from '@/composables/useTicketImageDraft'
import { formatDateTime } from '@/utils/format'
import {
  extractClipboardImageFiles,
  type PendingTicketImage,
} from '@/utils/ticketImages'

const NEAR_BOTTOM_THRESHOLD_PX = 80

const props = withDefaults(
  defineProps<{
    mode: 'user' | 'admin'
    tickets: SupportTicket[]
    listLoading?: boolean
    listError?: string
    statusFilter: SupportTicketStatus | ''
    page: number
    pageSize: number
    total: number
    activeTicket: SupportTicket | null
    messages: SupportTicketMessage[]
    detailLoading?: boolean
    canAct?: boolean
    submitting?: boolean
    closing?: boolean
    handingOff?: boolean
    detailError?: string
    replySuccessToken?: number
  }>(),
  {
    listLoading: false,
    listError: '',
    detailLoading: false,
    canAct: false,
    submitting: false,
    closing: false,
    handingOff: false,
    detailError: '',
    replySuccessToken: 0,
  }
)

const emit = defineEmits<{
  (e: 'update:statusFilter', value: SupportTicketStatus | ''): void
  (e: 'filter-change', value: SupportTicketStatus | ''): void
  (e: 'refresh'): void
  (e: 'create'): void
  (e: 'select-ticket', ticket: SupportTicket): void
  (e: 'back'): void
  (e: 'update:page', page: number): void
  (e: 'reply', payload: TicketReplyPayload): void
  (e: 'close-ticket'): void
  (e: 'handoff'): void
}>()

const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const imageDraft = useTicketImageDraft()
const blobStore = useTicketAttachmentBlobs()

const replyDraft = ref('')
const replyValidationError = ref('')
const confirmingClose = ref(false)
const fileInputRef = ref<HTMLInputElement | null>(null)
const messageListRef = ref<HTMLElement | null>(null)

// Scroll state
const isNearBottom = ref(true)
const hasUnreadBelow = ref(false)
let forceScrollNext = false

// IME composition tracking (handles both Chrome/Firefox and Safari Enter timing)
const isComposing = ref(false)
let lastCompositionEndAt = 0

// Full-size image lightbox state
const previewVisible = ref(false)
const previewItems = ref<TicketPreviewImageItem[]>([])
const previewIndex = ref(0)

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / Math.max(1, props.pageSize))))

const routingPending = computed(() => props.activeTicket?.ai_route === 'pending')
const routeColors = { billing: 'warning', engineering: 'primary', pending: 'neutral', failed: 'error' } as const

const statusFilterOptions = computed(() => [
  { value: '', label: t('tickets.filters.allStatuses') },
  { value: 'open', label: t('tickets.status.open') },
  { value: 'answered', label: t('tickets.status.answered') },
  { value: 'closed', label: t('tickets.status.closed') },
])

const canRetryReply = computed(() => {
  if (!props.activeTicket || props.activeTicket.status === 'closed' || !props.canAct || props.detailLoading) {
    return false
  }
  return replyDraft.value.trim().length > 0 || imageDraft.count.value > 0
})

const statusTagColor = (status: SupportTicketStatus) => {
  switch (status) {
    case 'open':
      return 'primary'
    case 'answered':
      return 'success'
    case 'closed':
      return 'neutral'
  }
}

const isSelfMessage = (msg: SupportTicketMessage): boolean => {
  return props.mode === 'admin' ? msg.role === 'staff' : msg.role === 'user'
}

const senderDisplayLabel = (msg: SupportTicketMessage): string => {
  if (isSelfMessage(msg)) {
    return props.mode === 'admin'
      ? `${t('tickets.roles.staff')} (${t('tickets.roles.me')})`
      : t('tickets.roles.me')
  }
  if (msg.role === 'staff') {
    return t('tickets.roles.staff')
  }
  if (props.mode === 'admin' && props.activeTicket) {
    return `${t('tickets.roles.user')} #${props.activeTicket.user_id}`
  }
  return t('tickets.roles.user')
}

const handleStatusSelect = (value: unknown) => {
  const next = (typeof value === 'string' ? value : '') as SupportTicketStatus | ''
  emit('update:statusFilter', next)
}

const handleStatusChange = (value: unknown) => {
  const next = (typeof value === 'string' ? value : '') as SupportTicketStatus | ''
  emit('filter-change', next)
}

const copyRequestId = async () => {
  if (!props.activeTicket?.request_id) return
  await copyToClipboard(props.activeTicket.request_id)
}

const getAttachmentEntry = (attachmentId: number) => {
  if (!props.activeTicket) return undefined
  return blobStore.getEntry(props.mode, props.activeTicket.id, attachmentId)
}

const retryAttachment = (attachmentId: number) => {
  if (!props.activeTicket) return
  blobStore.retry(props.mode, props.activeTicket.id, attachmentId)
}

const openMessageAttachmentPreview = (msg: SupportTicketMessage, clickedId: number) => {
  if (!props.activeTicket || !msg.attachments) return
  const loadedItems: TicketPreviewImageItem[] = []
  let targetIdx = 0

  for (const att of msg.attachments) {
    const entry = blobStore.getEntry(props.mode, props.activeTicket.id, att.id)
    if (entry?.status === 'loaded' && entry.url) {
      if (att.id === clickedId) {
        targetIdx = loadedItems.length
      }
      loadedItems.push({
        url: entry.url,
        name: att.file_name,
        size: att.size,
        width: att.width,
        height: att.height,
      })
    }
  }

  if (loadedItems.length === 0) return
  previewItems.value = loadedItems
  previewIndex.value = targetIdx
  previewVisible.value = true
}

const openPendingImagePreview = (clicked: PendingTicketImage) => {
  const list: TicketPreviewImageItem[] = imageDraft.items.value.map((item) => ({
    url: item.previewUrl,
    name: item.name,
    size: item.size,
  }))
  const idx = imageDraft.items.value.findIndex((item) => item.uid === clicked.uid)
  previewItems.value = list
  previewIndex.value = Math.max(0, idx)
  previewVisible.value = true
}

const triggerFilePicker = () => {
  if (props.submitting || props.closing || props.handingOff || imageDraft.isFull.value) return
  fileInputRef.value?.click()
}

const handleFileInputChange = async (event: Event) => {
  const input = event.target as HTMLInputElement | null
  if (!input?.files || input.files.length === 0) return
  await imageDraft.addFiles(input.files)
  input.value = ''
  if (replyValidationError.value && imageDraft.count.value > 0) {
    replyValidationError.value = ''
  }
}

const handleComposerPaste = async (event: ClipboardEvent) => {
  if (props.submitting || props.closing || props.handingOff) return
  const files = extractClipboardImageFiles(event.clipboardData)
  if (files.length === 0) return

  const plainText = event.clipboardData?.getData('text/plain') ?? ''
  // Only prevent default when pasting pure image(s), so pasted text/stack traces remain intact
  if (!plainText) {
    event.preventDefault()
  }
  await imageDraft.addFiles(files)
  if (replyValidationError.value && imageDraft.count.value > 0) {
    replyValidationError.value = ''
  }
}

const handleCompositionStart = () => {
  isComposing.value = true
}

const handleCompositionEnd = () => {
  isComposing.value = false
  lastCompositionEndAt = Date.now()
}

const handleComposerKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Enter') return
  if (event.shiftKey || event.ctrlKey || event.metaKey || event.altKey) return
  if (
    event.isComposing ||
    isComposing.value ||
    event.keyCode === 229 ||
    Date.now() - lastCompositionEndAt < 50
  ) {
    return
  }
  event.preventDefault()
  submitReply()
}

const submitReply = () => {
  if (
    !props.canAct ||
    props.detailLoading ||
    props.submitting ||
    props.closing ||
    props.handingOff ||
    !props.activeTicket ||
    props.activeTicket.status === 'closed'
  ) {
    return
  }

  const body = replyDraft.value
  const hasBody = body.trim().length > 0
  const files = imageDraft.getFiles()

  if (!hasBody && files.length === 0) {
    replyValidationError.value = t('tickets.validation.bodyOrImagesRequired')
    return
  }
  if (body.length > TICKET_LIMITS.bodyMax) {
    replyValidationError.value = t('tickets.validation.bodyTooLong', { max: TICKET_LIMITS.bodyMax })
    return
  }

  replyValidationError.value = ''
  emit('reply', { body: hasBody ? body : '', images: files })
}

const confirmCloseTicket = () => {
  if (
    !props.canAct ||
    props.detailLoading ||
    props.submitting ||
    props.closing ||
    props.handingOff ||
    !props.activeTicket ||
    props.activeTicket.status === 'closed'
  ) {
    return
  }
  confirmingClose.value = false
  emit('close-ticket')
}

const computeIsNearBottom = (el: HTMLElement): boolean => {
  return el.scrollHeight - el.scrollTop - el.clientHeight <= NEAR_BOTTOM_THRESHOLD_PX
}

const handleMessageListScroll = () => {
  const el = messageListRef.value
  if (!el) return
  const near = computeIsNearBottom(el)
  isNearBottom.value = near
  if (near) {
    hasUnreadBelow.value = false
  }
}

const scrollToBottom = async (force = false) => {
  await nextTick()
  const el = messageListRef.value
  if (!el) return
  if (force || isNearBottom.value) {
    el.scrollTop = el.scrollHeight
    isNearBottom.value = true
    hasUnreadBelow.value = false
  }
}

// Sync authenticated attachment blobs whenever active ticket or messages change
watch(
  [() => props.mode, () => props.activeTicket?.id ?? null, () => props.messages],
  ([mode, ticketId, messages]) => {
    const allAttachments: SupportTicketAttachment[] = []
    for (const msg of messages) {
      if (msg.attachments && msg.attachments.length > 0) {
        for (const att of msg.attachments) {
          allAttachments.push(att)
        }
      }
    }
    blobStore.syncAttachments(mode, ticketId, allAttachments)
  },
  { immediate: true }
)

// Reset composer & scroll state when switching tickets (NOT on 4s silent polling!)
watch(
  () => props.activeTicket?.id ?? null,
  (nextId, prevId) => {
    if (nextId !== prevId) {
      confirmingClose.value = false
      replyValidationError.value = ''
      replyDraft.value = ''
      imageDraft.clear()
      previewVisible.value = false
      previewItems.value = []
      isNearBottom.value = true
      hasUnreadBelow.value = false
      forceScrollNext = true
    }
  }
)

// Clear draft & pending images ONLY when parent confirms reply succeeded
watch(
  () => props.replySuccessToken,
  (nextVal, prevVal) => {
    if (nextVal !== prevVal && nextVal > 0) {
      replyDraft.value = ''
      replyValidationError.value = ''
      imageDraft.clear()
      forceScrollNext = true
      void scrollToBottom(true)
    }
  }
)

// Scroll behavior when messages update (initial load, new reply, or 4s silent poll)
watch(
  () => [props.activeTicket?.id ?? null, props.detailLoading, props.messages.length, props.messages[props.messages.length - 1]?.id ?? null],
  async ([ticketId, loading, len, lastId], [prevTicketId, prevLoading, prevLen, prevLastId]) => {
    if (!ticketId || loading) return

    const switchedOrLoaded =
      ticketId !== prevTicketId || (prevLoading && !loading)

    if (switchedOrLoaded || forceScrollNext) {
      forceScrollNext = false
      await scrollToBottom(true)
      return
    }

    const hasNewMessages =
      (typeof len === 'number' && typeof prevLen === 'number' && len > prevLen) ||
      (lastId !== null && lastId !== prevLastId)

    if (hasNewMessages) {
      const el = messageListRef.value
      const near = el ? computeIsNearBottom(el) : isNearBottom.value
      isNearBottom.value = near
      if (near) {
        await scrollToBottom(true)
      } else {
        hasUnreadBelow.value = true
      }
    }
  },
  { flush: 'post' }
)

watch(replyDraft, () => {
  if (replyValidationError.value) {
    replyValidationError.value = ''
  }
})
</script>
