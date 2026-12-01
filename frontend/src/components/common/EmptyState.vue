<template>
  <div class="flex flex-col items-center justify-center px-4 py-10 text-center">
    <AEmpty>
      <template #image>
        <div
          class="mx-auto mb-2 flex size-12 items-center justify-center rounded-xl border border-border bg-muted/50 text-muted-foreground"
        >
          <slot name="icon">
            <component v-if="icon" :is="icon" class="size-5 text-muted-foreground" aria-hidden="true" />
            <svg
              v-else
              class="size-5 text-muted-foreground"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              stroke-width="1.5"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M20 13V6a2 2 0 00-2-2H6a2 2 0 00-2 2v7m16 0v5a2 2 0 01-2 2H6a2 2 0 01-2-2v-5m16 0h-2.586a1 1 0 00-.707.293l-2.414 2.414a1 1 0 01-.707.293h-3.172a1 1 0 01-.707-.293l-2.414-2.414A1 1 0 006.586 13H4"
              />
            </svg>
          </slot>
        </div>
      </template>

      <h3 class="text-sm font-medium text-foreground">
        {{ displayTitle }}
      </h3>
      <p v-if="description" class="mx-auto mt-1 max-w-sm text-xs text-muted-foreground">
        {{ description }}
      </p>
    </AEmpty>

    <div v-if="actionText || $slots.action" class="mt-4">
      <slot name="action">
        <component
          :is="actionTo ? 'RouterLink' : 'button'"
          v-if="actionText"
          :to="actionTo"
          @click="!actionTo && $emit('action')"
          class="btn btn-primary"
        >
          <Icon v-if="actionIcon" name="plus" size="sm" />
          {{ actionText }}
        </component>
      </slot>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Component } from 'vue'
import AEmpty from '@arco-design/web-vue/es/empty'
import '@arco-design/web-vue/es/empty/style/css.js'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()

interface Props {
  icon?: Component | string
  title?: string
  description?: string
  actionText?: string
  actionTo?: string | object
  actionIcon?: boolean
  message?: string
}

const props = withDefaults(defineProps<Props>(), {
  description: '',
  actionIcon: true,
})

const displayTitle = computed(() => props.title || t('common.noData'))

defineEmits(['action'])
</script>
