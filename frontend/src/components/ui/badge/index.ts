export { default as Badge } from './Badge.vue'

export type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'outline'

export interface BadgeVariants {
  variant?: BadgeVariant
}

export function badgeVariants(options?: BadgeVariants): string {
  const variant = options?.variant ?? 'default'
  const base =
    'inline-flex items-center justify-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap'
  const styles: Record<BadgeVariant, string> = {
    default: 'bg-primary/12 text-primary border border-primary/25',
    secondary: 'bg-secondary text-secondary-foreground border border-border/70',
    destructive: 'bg-destructive/12 text-destructive border border-destructive/25',
    outline: 'bg-transparent text-foreground border border-border',
  }
  return `${base} ${styles[variant]}`
}
