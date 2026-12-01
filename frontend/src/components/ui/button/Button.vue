<script lang="ts">
import { cloneVNode, Comment, computed, defineComponent, h, isVNode, mergeProps, type HTMLAttributes, type PropType } from 'vue'
import AButton from '@arco-design/web-vue/es/button'
import { cn } from '@/lib/utils'
import { buttonVariants, type ButtonSize, type ButtonVariant } from '.'

export default defineComponent({
  name: 'UiButton',
  inheritAttrs: false,
  props: {
    variant: {
      type: String as PropType<ButtonVariant>,
      default: 'default',
    },
    size: {
      type: String as PropType<ButtonSize>,
      default: 'default',
    },
    as: {
      type: [String, Object] as PropType<string | Record<string, unknown>>,
      default: 'button',
    },
    asChild: {
      type: Boolean,
      default: false,
    },
    class: {
      type: [String, Array, Object] as PropType<HTMLAttributes['class']>,
      default: undefined,
    },
  },
  setup(props, { attrs, slots }) {
    const arcoType = computed<'primary' | 'secondary' | 'outline' | 'text'>(() => {
      switch (props.variant) {
        case 'outline':
          return 'outline'
        case 'secondary':
          return 'secondary'
        case 'ghost':
        case 'link':
          return 'text'
        default:
          return 'primary'
      }
    })

    const arcoStatus = computed<'normal' | 'danger'>(() =>
      props.variant === 'destructive' ? 'danger' : 'normal',
    )

    const arcoSize = computed<'mini' | 'small' | 'medium' | 'large'>(() => {
      if (props.size === 'icon-xs') return 'mini'
      if (props.size === 'sm' || props.size === 'icon-sm') return 'small'
      if (props.size === 'lg' || props.size === 'icon-lg') return 'large'
      return 'medium'
    })

    const extraSizeClass = computed(() => {
      switch (props.size) {
        case 'icon':
          return '!w-9 !h-9 !p-0'
        case 'icon-xs':
          return '!w-6 !h-6 !p-0 [&_svg:not([class*="size-"])]:size-3'
        case 'icon-sm':
          return '!w-8 !h-8 !p-0'
        case 'icon-lg':
          return '!w-10 !h-10 !p-0'
        case 'sm':
          return 'h-8 px-3 text-xs'
        case 'lg':
          return 'h-10 px-6 text-sm'
        default:
          return 'h-9 px-4 text-sm'
      }
    })

    return () => {
      const dataAttrs = {
        'data-slot': 'button',
        'data-variant': props.variant,
        'data-size': props.size,
      }

      if (props.asChild) {
        const children = slots.default?.() ?? []
        const target = children.find((node) => isVNode(node) && node.type !== Comment)
        if (target && isVNode(target)) {
          const merged = mergeProps(
            attrs,
            dataAttrs,
            { class: cn(buttonVariants({ variant: props.variant, size: props.size }), props.class) },
          )
          return cloneVNode(target, merged, true)
        }
      }

      if (props.as !== 'button') {
        return h(
          props.as as any,
          mergeProps(attrs, dataAttrs, {
            class: cn(buttonVariants({ variant: props.variant, size: props.size }), props.class),
          }),
          slots.default?.(),
        )
      }

      const { type: nativeType, disabled, loading, ...restAttrs } = attrs as Record<string, any>
      const htmlType =
        nativeType === 'submit' || nativeType === 'reset' || nativeType === 'button'
          ? nativeType
          : 'button'

      return h(
        AButton,
        mergeProps(restAttrs, dataAttrs, {
          type: arcoType.value,
          status: arcoStatus.value,
          size: arcoSize.value,
          htmlType,
          disabled: Boolean(disabled),
          loading: Boolean(loading),
          class: cn(
            'inline-flex items-center justify-center gap-2 font-medium',
            props.variant === 'link' && 'underline-offset-4 hover:underline',
            extraSizeClass.value,
            props.class,
          ),
        }),
        { default: () => slots.default?.() },
      )
    }
  },
})
</script>
