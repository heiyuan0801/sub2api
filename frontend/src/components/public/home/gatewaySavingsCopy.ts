import { resolveGrowthLocale, type GrowthLocale } from '@/features/overseas/growthCopy'
import { getWave2Copy } from '@/features/overseas/playgroundCopy'

// A group's own base prices may differ from the provider's official prices.
const estimates: Record<GrowthLocale, { subtitle: string; monthlySpendLabel: string; yourCostLabel: string }> = {
  en: {
    subtitle: 'Compare base prices with the selected group rate. Estimates use the first tier and exclude peak pricing.',
    monthlySpendLabel: 'Monthly spend at base prices',
    yourCostLabel: 'Estimated cost',
  },
  zh: {
    subtitle: '按所选分组的标准时段、首档基础价和适用倍率估算，不含高峰时段加价。',
    monthlySpendLabel: '每月预算（按原价）',
    yourCostLabel: '预计费用',
  },
  'zh-TW': {
    subtitle: '依所選群組的一般時段、首級基礎價及適用倍率估算，不含尖峰時段加價。',
    monthlySpendLabel: '每月預算（按原價）',
    yourCostLabel: '預估費用',
  },
  ja: {
    subtitle: '選択したグループの通常時間帯の第1段階の基本料金と倍率で試算します。ピーク料金は含みません。',
    monthlySpendLabel: '基本料金での月間予算',
    yourCostLabel: '見積額',
  },
  ko: {
    subtitle: '선택한 그룹의 기본 시간대 첫 구간 단가와 배율로 추정합니다. 피크 시간 할증은 제외됩니다.',
    monthlySpendLabel: '기본 요금 기준 월 예산',
    yourCostLabel: '예상 비용',
  },
  es: {
    subtitle: 'Estimación según el precio base del primer tramo y el multiplicador del grupo, sin recargos en horas punta.',
    monthlySpendLabel: 'Gasto mensual a precio base',
    yourCostLabel: 'Coste estimado',
  },
  fr: {
    subtitle: 'Estimation au tarif de base du premier palier avec le coefficient du groupe, hors majoration en heures de pointe.',
    monthlySpendLabel: 'Budget mensuel au tarif de base',
    yourCostLabel: 'Coût estimé',
  },
  de: {
    subtitle: 'Schätzung mit dem Grundpreis der ersten Stufe und dem Gruppenfaktor, ohne Spitzenzuschläge.',
    monthlySpendLabel: 'Monatsbudget zum Grundpreis',
    yourCostLabel: 'Geschätzte Kosten',
  },
  'pt-BR': {
    subtitle: 'Estimativa com o preço base da primeira faixa e o multiplicador do grupo, sem acréscimos de horário de pico.',
    monthlySpendLabel: 'Gasto mensal pelo preço base',
    yourCostLabel: 'Custo estimado',
  },
}

export function gatewaySavingsCopy(locale: string) {
  return { ...getWave2Copy(locale).calculator, ...estimates[resolveGrowthLocale(locale)] }
}
