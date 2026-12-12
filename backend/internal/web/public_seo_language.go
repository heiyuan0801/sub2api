package web

type seoText struct {
	title       string
	description string
}

type seoLanguage struct {
	code      string
	tag       string
	openGraph string
	home      seoText
	market    seoText
	download  seoText
	docs      seoText
	blog      seoText
}

// Keep these labels aligned with frontend/src/i18n locale metadata.
var seoLanguages = []seoLanguage{
	{
		code: "en", tag: "en", openGraph: "en_US",
		home:     seoText{"AI Model API Gateway", "Access AI models through a unified API and browse model pricing and integration guides."},
		market:   seoText{"Model Market", "Compare AI models and see input, output and cache prices by group."},
		download: seoText{"Download WeiLai Desktop", "Get the WeiLai AI coding assistant for macOS and Windows, with the latest installers and release notes."},
		docs:     seoText{"API Documentation", "Learn how to connect to the AI API, configure clients and manage API keys."},
		blog:     seoText{"Blog", "Product updates, engineering notes, and guides from our team."},
	},
	{
		code: "zh", tag: "zh-Hans", openGraph: "zh_CN",
		home:     seoText{"AI 模型 API 网关", "通过统一 API 接入 AI 模型，查看模型定价和接入指南。"},
		market:   seoText{"模型市场", "按分组比较 AI 模型的输入、输出和缓存价格。"},
		download: seoText{"下载 WeiLai 桌面版", "下载适用于 macOS 和 Windows 的 WeiLai AI 编程助手，查看最新版本说明和安装包。"},
		docs:     seoText{"API 文档", "查看 AI API 接入、客户端配置和 API 密钥管理指南。"},
		blog:     seoText{"博客", "查看产品更新、工程实践与使用指南。"},
	},
	{
		code: "zh-TW", tag: "zh-Hant", openGraph: "zh_TW",
		home:     seoText{"AI 模型 API 閘道", "透過統一 API 串接 AI 模型，查看模型價格與串接指南。"},
		market:   seoText{"模型市場", "依群組比較 AI 模型的輸入、輸出與快取價格。"},
		download: seoText{"下載 WeiLai 桌面版", "下載適用於 macOS 和 Windows 的 WeiLai AI 程式設計助手，查看最新版本說明與安裝檔。"},
		docs:     seoText{"API 文件", "查看 AI API 串接、用戶端設定與 API 金鑰管理指南。"},
		blog:     seoText{"部落格", "查看產品更新、工程實踐與使用指南。"},
	},
	{
		code: "ja", tag: "ja", openGraph: "ja_JP",
		home:     seoText{"AIモデル APIゲートウェイ", "統一APIでAIモデルに接続し、モデルの料金と導入ガイドを確認できます。"},
		market:   seoText{"モデルマーケット", "AIモデルの入力・出力・キャッシュ料金をグループ別に比較できます。"},
		download: seoText{"WeiLai デスクトップ版をダウンロード", "macOS と Windows 向けの AI コーディングアシスタント WeiLai の最新版とリリースノート。"},
		docs:     seoText{"APIドキュメント", "AI APIの接続、クライアントの設定、APIキーの管理方法をご案内します。"},
		blog:     seoText{"ブログ", "製品のアップデート、技術ノート、活用ガイドをお届けします。"},
	},
	{
		code: "ko", tag: "ko", openGraph: "ko_KR",
		home:     seoText{"AI 모델 API 게이트웨이", "통합 API로 AI 모델에 연결하고 모델 요금과 연동 가이드를 확인하세요."},
		market:   seoText{"모델 마켓", "AI 모델의 입력, 출력, 캐시 요금을 그룹별로 비교하세요."},
		download: seoText{"WeiLai 데스크톱 다운로드", "macOS와 Windows용 WeiLai AI 코딩 도우미의 최신 설치 파일과 릴리스 노트를 확인하세요."},
		docs:     seoText{"API 문서", "AI API 연동, 클라이언트 설정, API 키 관리 가이드를 확인하세요."},
		blog:     seoText{"블로그", "제품 업데이트, 엔지니어링 노트 및 사용 가이드를 확인하세요."},
	},
	{
		code: "es", tag: "es", openGraph: "es_ES",
		home:     seoText{"Pasarela API para modelos de IA", "Accede a modelos de IA mediante una API unificada y consulta precios y guías de integración."},
		market:   seoText{"Catálogo de modelos", "Compara modelos de IA y consulta los precios de entrada, salida y caché por grupo."},
		download: seoText{"Descargar WeiLai para escritorio", "Descarga el asistente de programación con IA WeiLai para macOS y Windows y consulta las últimas novedades."},
		docs:     seoText{"Documentación de la API", "Aprende a conectarte a la API, configurar clientes y gestionar claves de API."},
		blog:     seoText{"Blog", "Novedades del producto, notas de ingeniería y guías prácticas de nuestro equipo."},
	},
	{
		code: "fr", tag: "fr", openGraph: "fr_FR",
		home:     seoText{"Passerelle API pour les modèles d’IA", "Accédez aux modèles d’IA via une API unifiée et consultez les tarifs et guides d’intégration."},
		market:   seoText{"Catalogue des modèles", "Comparez les modèles d’IA et les tarifs d’entrée, de sortie et de cache par groupe."},
		download: seoText{"Télécharger WeiLai pour ordinateur", "Téléchargez WeiLai, assistant de programmation IA pour macOS et Windows, et consultez les dernières notes de version."},
		docs:     seoText{"Documentation de l’API", "Connectez-vous à l’API, configurez vos clients et gérez vos clés d’API."},
		blog:     seoText{"Blog", "Actualités produit, notes d’ingénierie et guides pratiques de notre équipe."},
	},
	{
		code: "de", tag: "de", openGraph: "de_DE",
		home:     seoText{"API-Gateway für KI-Modelle", "Greifen Sie über eine einheitliche API auf KI-Modelle zu und finden Sie Preise und Integrationsanleitungen."},
		market:   seoText{"Modellkatalog", "Vergleichen Sie KI-Modelle sowie Eingabe-, Ausgabe- und Cachepreise nach Gruppe."},
		download: seoText{"WeiLai Desktop herunterladen", "WeiLai für macOS und Windows herunterladen. Hier finden Sie die neuesten Installationsdateien und Versionshinweise."},
		docs:     seoText{"API-Dokumentation", "Richten Sie den API-Zugriff ein, konfigurieren Sie Clients und verwalten Sie API-Schlüssel."},
		blog:     seoText{"Blog", "Produkt-Updates, Engineering-Notizen und Leitfäden von unserem Team."},
	},
	{
		code: "pt-BR", tag: "pt-BR", openGraph: "pt_BR",
		home:     seoText{"Gateway de API para modelos de IA", "Acesse modelos de IA por uma API unificada e consulte preços e guias de integração."},
		market:   seoText{"Catálogo de modelos", "Compare modelos de IA e consulte os preços de entrada, saída e cache por grupo."},
		download: seoText{"Baixar WeiLai Desktop", "Baixe o assistente de programação com IA WeiLai para macOS e Windows e consulte as últimas notas de versão."},
		docs:     seoText{"Documentação da API", "Saiba como acessar a API, configurar clientes e gerenciar chaves de API."},
		blog:     seoText{"Blog", "Novidades do produto, notas de engenharia e guias da nossa equipe."},
	},
}
