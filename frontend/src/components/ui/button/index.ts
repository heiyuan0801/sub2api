export { default as Button } from './Button.vue'

export type ButtonVariant = 'default' | 'destructive' | 'outline' | 'secondary' | 'ghost' | 'link'
export type ButtonSize = 'default' | 'sm' | 'lg' | 'icon' | 'icon-xs' | 'icon-sm' | 'icon-lg'

export interface ButtonVariants {
  variant?: ButtonVariant
  size?: ButtonSize
}

export function buttonVariants(options?: ButtonVariants): string {
  const variant = options?.variant ?? 'default'
  const size = options?.size ?? 'default'

  const base =
    'arco-btn arco-btn-shape-square inline-flex items-center justify-center gap-2 whitespace-nowrap font-medium transition-all disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 outline-none'

  const variantClasses: Record<ButtonVariant, string> = {
    default: 'arco-btn-primary arco-btn-status-normal',
    destructive: 'arco-btn-primary arco-btn-status-danger',
    outline: 'arco-btn-outline arco-btn-status-normal',
    secondary: 'arco-btn-secondary arco-btn-status-normal',
    ghost: 'arco-btn-text arco-btn-status-normal',
    link: 'arco-btn-text arco-btn-status-normal underline-offset-4 hover:underline',
  }

  const sizeClasses: Record<ButtonSize, string> = {
    default: 'arco-btn-size-medium h-9 px-4 text-sm',
    sm: 'arco-btn-size-small h-8 px-3 text-xs',
    lg: 'arco-btn-size-large h-10 px-6 text-sm',
    icon: 'arco-btn-size-medium arco-btn-only-icon size-9 p-0',
    'icon-xs': 'arco-btn-size-mini arco-btn-only-icon size-6 p-0 [&_svg:not([class*="size-"])]:size-3',
    'icon-sm': 'arco-btn-size-small arco-btn-only-icon size-8 p-0',
    'icon-lg': 'arco-btn-size-large arco-btn-only-icon size-10 p-0',
  }

  return `${base} ${variantClasses[variant]} ${sizeClasses[size]}`
}
