export default {
  monitorCommon: {
    status: {
      operational: 'Operational',
      degraded: 'Degraded',
      failed: 'Failed',
      error: 'Error',
      unknown: '-'
    },
    providers: {
      openai: 'OpenAI',
      anthropic: 'Anthropic',
      gemini: 'Gemini',
      grok: 'Grok',
      antigravity: 'Antigravity',
      kimi: 'Kimi',
      zhipu: 'Zhipu GLM',
      deepseek: 'DeepSeek',
      minimax: 'MiniMax',
      qwen: 'Qwen',
      opencode_go: 'OpenCode',
      ollama_cloud: 'Ollama Cloud',
      video: 'AI Video'
    },
    // Check modes (how a monitor performs its checks)
    checkMode: {
      probe: 'Probe',
      quota: 'Quota',
      quota_probe: 'Probe + Quota'
    },
    // Quota snapshot rendering (MonitorQuotaView, shared by admin + user views)
    quota: {
      unavailable: 'Quota unavailable',
      windows: {
        '5h': '5h',
        '7d': '7d',
        '7dSonnet': '7d Sonnet',
        '7dFable': '7d Fable',
        weekly: 'Weekly',
        monthly: 'Monthly',
        daily: 'Daily',
        '30d': '30d',
        total: 'Total'
      },
      labels: {
        requests: 'Requests',
        tokens: 'Tokens',
        shared: 'Shared',
        pro: 'Pro',
        flash: 'Flash'
      }
    },
    extraModelsHeader: 'Extra Models',
    extraModelsEmpty: 'No extra models',
    latencyEmpty: '-',
    availabilityPrefix: 'Availability',
    dialogLatency: 'Dialog Latency',
    endpointPing: 'Endpoint PING',
    history60pts: 'HISTORY ({n} PTS)',
    nextUpdateIn: 'NEXT UPDATE IN {n}s',
    past: 'PAST',
    now: 'NOW',
    maintenancePaused: 'Maintenance · timeline paused',
    extraModelsCount: '+ {n} models',
    pollEvery: '{n}s polling',
    updatedAt: 'Updated {time}',
    relativeSecondsAgo: '{n}s ago',
    relativeMinutesAgo: '{n}m ago',
    relativeHoursAgo: '{n}h ago',
    relativeDaysAgo: '{n}d ago',
    copyModel: 'Copy model ID',
    copiedModel: 'Copied',
    dialogLatencyShort: 'Dialog',
    pingShort: 'PING',
    noRecord: 'No record',
    extraModelIssues: '{n} extra model issue(s)'
  },

  // Channel Status (user-facing read-only view)
  channelStatus: {
    last24h: 'Last 24 hours',
    sortBy24h: 'Sort by 24h availability',
    websiteStatus: 'Website status',
    uptime: { up: 'Operational', down: 'Error', maintenance: 'Maintenance', unknown: 'Unknown' },
    opensInNewTab: '(opens in a new tab)',
    title: 'Channel Status',
    description: 'Inspect channel availability, latency and recent status',
    searchPlaceholder: 'Search channels, groups or models...',
    allProviders: 'All Providers',
    loadError: 'Failed to load channel status',
    detailLoadError: 'Failed to load channel detail',
    detailTitle: 'Channel Detail',
    closeDetail: 'Close',
    adminSettings: 'Monitor Settings',
    windowTab: {
      '7d': '7 days',
      '15d': '15 days',
      '30d': '30 days'
    },
    shortStatus: { operational: 'Healthy', degraded: 'Degraded', unavailable: 'Failed', unknown: 'Unknown' },
    lastSnapshot: 'Showing the last snapshot.',
    overall: {
      operational: 'OPERATIONAL',
      degraded: 'DEGRADED',
      unavailable: 'All checks failed',
      unknown: 'Unknown'
    },
    kpi: {
      healthyChannels: 'Healthy Channels',
      healthyRatio: '{healthy} / {total} online',
      unknownCount: '{n} unknown',
      issuesBadge: '{n} issue(s)',
      avgAvailability: '{window} Primary model availability',
      avgLatency: 'Primary · Avg full response time',
      avgPingSub: 'Avg PING {ms} ms',
      lastChecked: 'Latest Check',
      noChecksYet: 'No probes yet'
    },
    toolbar: {
      allStatus: 'All',
      issuesOnly: 'Issues',
      sort: 'Sort channels',
      sortDefault: 'Default Order',
      sortIssuesFirst: 'Issues First',
      sortLatencyAsc: 'Lowest Latency',
      sortAvailabilityDesc: 'Highest Availability',
      viewRows: 'List View',
      viewCards: 'Card View',
      resetFilters: 'Reset Filters',
      noMatchTitle: 'No matching channels',
      noMatchDescription: 'Try adjusting your provider, status, or search filter.'
    },
    table: {
      colGroup: 'Channel / Group',
      colModel: 'Test Model',
      colStatus: 'Latest Status',
      colHeartbeat: 'Last {n} Checks · Old → New',
      colMetrics: 'Uptime / Latency',
      colLastChecked: 'Last Check',
      groupType: '{provider} Channels',
      groupSummary: '{total} channels · {healthy} operational',
      showingCount: 'Showing {shown} / {total} channels',
      legendOperational: 'Operational',
      legendDegraded: 'Degraded',
      legendFailed: 'Failed',
      legendEmpty: 'No record',
      clickForDetails: 'Click row to inspect details',
      collapseAll: 'Collapse all',
      expandAll: 'Expand all'
    },
    detail: {
      trendTitle: 'Recent Latency Trend ({n} probes)',
      p50Latency: 'P50 Dialog Latency',
      p95Latency: 'P95 Dialog Latency',
      avgPing: 'Avg Endpoint PING',
      latestStatus: 'Latest Status',
      noTrendData: 'No recent probe samples available for trend chart.',
      modelsSection: 'Monitored Models'
    },
    columns: {
      name: 'Name',
      provider: 'Provider',
      groupName: 'Group',
      primaryModel: 'Primary Model',
      availability7d: '7d Availability',
      latency: 'Latency (ms)'
    },
    detailColumns: {
      model: 'Model',
      latestStatus: 'Latest Status',
      latestLatency: 'Latest Latency (ms)',
      availability7d: '7d Availability',
      availability15d: '15d Availability',
      availability30d: '30d Availability',
      avgLatency7d: '7d Avg Latency (ms)'
    },
    empty: {
      title: 'No channels available',
      description: 'No monitored channels have been configured yet.'
    }
  },
}
