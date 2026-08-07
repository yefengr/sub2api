export default {
  quotaPools: {
    title: '共享额度池',
    description: '统一管理多个上游账号共享的额度、探测凭据和使用状态',
    searchPlaceholder: '搜索额度池名称',
    allPlatforms: '全部平台',
    createAction: '新建额度池',
    createTitle: '新建共享额度池',
    editTitle: '编辑共享额度池',
    deleteTitle: '删除共享额度池',
    deleteMessage: '确定删除“{name}”吗？已绑定账号必须先解除绑定。',
    createSuccess: '额度池已创建',
    updateSuccess: '额度池已更新',
    deleteSuccess: '额度池已删除',
    probeSuccess: '额度探测已完成',
    loadFailed: '加载额度池失败',
    saveFailed: '保存额度池失败',
    deleteFailed: '删除额度池失败',
    probeFailed: '额度探测失败',
    probeAction: '立即探测',
    manualProbeUnavailable: '手动额度池不支持探测',
    remaining: '剩余',
    totalUsage: '累计',
    probedValue: '以上游探测为准',
    lastProbe: '探测',
    unlimited: '不限',
    noEndpoint: '未配置地址',
    selectAccount: '请选择来源账号',
    noMatchingAccounts: '当前平台没有可选账号',
    keepExistingKey: '留空则保留现有密钥',
    enabledHint: '停用后不再参与共享额度调度和自动探测。',
    platforms: {
      anthropic: 'Anthropic',
      openai: 'OpenAI',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      grok: 'Grok'
    },
    columns: {
      name: '名称',
      platform: '平台',
      source: '探测凭据',
      quota: '额度与用量',
      status: '状态',
      accounts: '绑定账号',
      updatedAt: '更新时间',
      actions: '操作'
    },
    fields: {
      name: '额度池名称',
      platform: '平台',
      quotaSource: '额度来源',
      credentialSource: '探测凭据来源',
      sourceAccount: '来源账号',
      probeBaseUrl: '独立探测地址',
      probeApiKey: '独立 API Key',
      totalLimit: '总额度',
      enabled: '启用额度池'
    },
    credentialSources: {
      account: '引用现有账号',
      standalone: '独立地址与密钥'
    },
    quotaSources: {
      manual: '手动',
      auto: '自动'
    },
    quotaSourceHints: {
      manual: '仅使用后台填写的额度限制',
      auto: '调用上游额度接口获取当前剩余额度'
    },
    probeStatuses: {
      unknown: '未探测',
      manual: '手动配置',
      ok: '正常',
      failed: '失败'
    },
    validation: {
      nameRequired: '请输入额度池名称',
      accountRequired: '请选择来源账号',
      endpointRequired: '请输入独立探测地址',
      apiKeyRequired: '请输入独立 API Key',
      nonNegativeLimits: '额度限制不能为负数'
    },
    groupSummary: {
      noPool: '无额度池',
      tooltip: '分组总剩余 {total}'
    }
  }
}
