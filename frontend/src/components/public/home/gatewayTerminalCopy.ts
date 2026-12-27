import type { LocaleCode } from '@/i18n/localeConfig'

const en = {
  title: 'Quickstart Code Terminal',
  copySnippet: 'Copy snippet',
  copied: 'Copied',
  exploreCatalog: 'Explore all models',
  openPlayground: 'Open Playground',
  liveCatalog: 'Live Gateway',
  protocolsReady: 'OpenAI · Anthropic · Gemini native protocols',
}

type DemoCopy = Record<keyof typeof en, string>

export const gatewayTerminalCopy: Record<LocaleCode, DemoCopy> = {
  en,
  zh: {
    title: '快速接入代码终端',
    copySnippet: '复制代码',
    copied: '已复制',
    exploreCatalog: '浏览全部模型',
    openPlayground: '打开演练场',
    liveCatalog: '实时网关',
    protocolsReady: '原生支持 OpenAI · Anthropic · Gemini 协议',
},
  'zh-TW': {
    title: '快速串接程式碼終端機',
    copySnippet: '複製程式碼',
    copied: '已複製',
    exploreCatalog: '瀏覽全部模型',
    openPlayground: '開啟演練場',
    liveCatalog: '即時閘道',
    protocolsReady: '原生支援 OpenAI · Anthropic · Gemini 協定',
},
  ja: {
    title: 'クイックスタート・コードターミナル',
    copySnippet: 'コードをコピー',
    copied: 'コピー済み',
    exploreCatalog: 'すべてのモデルを見る',
    openPlayground: 'Playground を開く',
    liveCatalog: 'ライブゲートウェイ',
    protocolsReady: 'OpenAI・Anthropic・Gemini ネイティブ互換',
},
  ko: {
    title: '빠른 시작 코드 터미널',
    copySnippet: '코드 복사',
    copied: '복사됨',
    exploreCatalog: '전체 모델 보기',
    openPlayground: 'Playground 열기',
    liveCatalog: '실시간 게이트웨이',
    protocolsReady: 'OpenAI · Anthropic · Gemini 네이티브 프로토콜',
},
  es: {
    title: 'Terminal de código rápido',
    copySnippet: 'Copiar código',
    copied: 'Copiado',
    exploreCatalog: 'Explorar todos los modelos',
    openPlayground: 'Abrir Playground',
    liveCatalog: 'Pasarela en vivo',
    protocolsReady: 'Protocolos nativos OpenAI · Anthropic · Gemini',
},
  fr: {
    title: 'Terminal de démarrage rapide',
    copySnippet: 'Copier le code',
    copied: 'Copié',
    exploreCatalog: 'Explorer tous les modèles',
    openPlayground: 'Ouvrir le Playground',
    liveCatalog: 'Passerelle active',
    protocolsReady: 'Protocoles natifs OpenAI · Anthropic · Gemini',
},
  de: {
    title: 'Schnellstart-Code-Terminal',
    copySnippet: 'Code kopieren',
    copied: 'Kopiert',
    exploreCatalog: 'Alle Modelle ansehen',
    openPlayground: 'Playground öffnen',
    liveCatalog: 'Live-Gateway',
    protocolsReady: 'Native Protokolle für OpenAI · Anthropic · Gemini',
},
  'pt-BR': {
    title: 'Terminal de início rápido',
    copySnippet: 'Copiar código',
    copied: 'Copiado',
    exploreCatalog: 'Explorar todos os modelos',
    openPlayground: 'Abrir Playground',
    liveCatalog: 'Gateway ao vivo',
    protocolsReady: 'Protocolos nativos OpenAI · Anthropic · Gemini',
},
}
