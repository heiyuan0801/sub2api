export default {
  monitorCommon: {
    status: {
      operational: '正常',
      degraded: '降级',
      failed: '失败',
      error: '错误',
      unknown: '-'
    },
    providers: {
      openai: 'OpenAI',
      anthropic: 'Anthropic',
      gemini: 'Gemini',
      grok: 'Grok',
      antigravity: 'Antigravity',
      kimi: 'Kimi',
      zhipu: '智谱 GLM',
      deepseek: 'DeepSeek',
      minimax: 'MiniMax',
      qwen: '千问',
      opencode_go: 'OpenCode',
      ollama_cloud: 'Ollama Cloud',
      video: 'AI 视频'
    },
    // 检查模式（监控条目的工作方式）
    checkMode: {
      probe: '探活',
      quota: '配额',
      quota_probe: '探活 + 配额'
    },
    // 配额快照展示（MonitorQuotaView，管理端与用户端共用）
    quota: {
      unavailable: '配额信息不可用',
      windows: {
        '5h': '5 小时',
        '7d': '7 天',
        '7dSonnet': '7 天 Sonnet',
        '7dFable': '7 天 Fable',
        weekly: '周',
        monthly: '月',
        daily: '日',
        '30d': '30 天',
        total: '总量'
      },
      labels: {
        requests: '请求',
        tokens: 'Token',
        shared: '共享',
        pro: 'Pro',
        flash: 'Flash'
      }
    },
    extraModelsHeader: '附加模型',
    extraModelsEmpty: '无附加模型',
    latencyEmpty: '-',
    availabilityPrefix: '可用性',
    dialogLatency: '对话延迟',
    endpointPing: '端点 PING',
    history60pts: '近 {n} 次记录',
    nextUpdateIn: '{n}s 后刷新',
    past: 'PAST',
    now: 'NOW',
    maintenancePaused: '维护中 · 已暂停时间线采集',
    extraModelsCount: '+ {n} 模型',
    pollEvery: '{n}s 轮询',
    updatedAt: '更新于 {time}',
    relativeSecondsAgo: '{n} 秒前',
    relativeMinutesAgo: '{n} 分钟前',
    relativeHoursAgo: '{n} 小时前',
    relativeDaysAgo: '{n} 天前',
    copyModel: '复制模型 ID',
    copiedModel: '已复制',
    dialogLatencyShort: '对话',
    pingShort: 'PING',
    noRecord: '无记录',
    extraModelIssues: '{n} 个附加模型异常'
  },

  // Channel Status (user-facing read-only view)
  channelStatus: {
    last24h: '近 24 小时',
    sortBy24h: '按近 24 小时可用率排序',
    websiteStatus: '网站状态',
    uptime: { up: '正常', down: '错误', maintenance: '维护中', unknown: '状态未知' },
    opensInNewTab: '（在新标签页打开）',
    title: '渠道状态',
    description: '查看渠道可用性、延迟和近期状态',
    searchPlaceholder: '搜索渠道、分组或模型...',
    allProviders: '全部供应商',
    loadError: '加载渠道状态失败',
    detailLoadError: '加载渠道详情失败',
    detailTitle: '渠道详情',
    closeDetail: '关闭',
    adminSettings: '管理监控配置',
    windowTab: {
      '7d': '7 天',
      '15d': '15 天',
      '30d': '30 天'
    },
    shortStatus: { operational: '正常', degraded: '异常', unavailable: '失败', unknown: '未知' },
    lastSnapshot: '正在显示上次快照。',
    overall: {
      operational: '正常',
      degraded: '部分异常或响应慢',
      unavailable: '全部检测失败',
      unknown: '暂无完整数据'
    },
    kpi: {
      healthyChannels: '健康渠道',
      healthyRatio: '{healthy} / {total} 正常',
      unknownCount: '{n} 项未知',
      issuesBadge: '{n} 项异常',
      avgAvailability: '{window}主模型平均可用率',
      avgLatency: '主模型平均完整响应耗时',
      avgPingSub: '平均 PING {ms} ms',
      lastChecked: '最近检测',
      noChecksYet: '暂无检测记录'
    },
    toolbar: {
      allStatus: '全部',
      issuesOnly: '异常与降级',
      sort: '渠道排序',
      sortDefault: '默认排序',
      sortIssuesFirst: '异常优先',
      sortLatencyAsc: '延迟由低到高',
      sortAvailabilityDesc: '可用率由高到低',
      viewRows: '列表视图',
      viewCards: '卡片视图',
      resetFilters: '重置筛选',
      noMatchTitle: '没有匹配的渠道',
      noMatchDescription: '请尝试调整供应商、状态筛选或搜索关键词。'
    },
    table: {
      colGroup: '分组 / 渠道',
      colModel: '测试模型',
      colStatus: '最近判定',
      colHeartbeat: '近 {n} 次检测 · 旧 → 新',
      colMetrics: '可用率 / 延迟',
      colLastChecked: '最近检测',
      groupType: '{provider} 类型',
      groupSummary: '{total} 组 · {healthy} 组正常',
      showingCount: '显示 {shown} / {total} 组',
      legendOperational: '绿色正常',
      legendDegraded: '黄色降级',
      legendFailed: '红色失败',
      legendEmpty: '灰色无记录',
      clickForDetails: '点击行查看多模型与延迟趋势详情',
      collapseAll: '全部折叠',
      expandAll: '全部展开'
    },
    detail: {
      trendTitle: '近期延迟趋势（近 {n} 次）',
      p50Latency: 'P50 对话延迟',
      p95Latency: 'P95 对话延迟',
      avgPing: '平均端点 PING',
      latestStatus: '最新状态',
      noTrendData: '暂无可用于绘制延迟趋势图的近期探测样本。',
      modelsSection: '监控模型明细'
    },
    columns: {
      name: '名称',
      provider: '供应商',
      groupName: '分组',
      primaryModel: '主模型',
      availability7d: '7 天可用率',
      latency: '延迟 (ms)'
    },
    detailColumns: {
      model: '模型',
      latestStatus: '最新状态',
      latestLatency: '最新延迟 (ms)',
      availability7d: '7 天可用率',
      availability15d: '15 天可用率',
      availability30d: '30 天可用率',
      avgLatency7d: '7 天平均延迟 (ms)'
    },
    empty: {
      title: '暂无可显示的渠道',
      description: '管理员尚未配置可监控的渠道。'
    }
  },
}
