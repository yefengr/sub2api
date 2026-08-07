export default {
  quotaPools: {
    title: 'Shared Quota Pools',
    description: 'Manage shared upstream quota, probe credentials, and usage status',
    searchPlaceholder: 'Search quota pools',
    allPlatforms: 'All platforms',
    createAction: 'Create pool',
    createTitle: 'Create shared quota pool',
    editTitle: 'Edit shared quota pool',
    deleteTitle: 'Delete shared quota pool',
    deleteMessage: 'Delete "{name}"? Bound accounts must be detached first.',
    createSuccess: 'Quota pool created',
    updateSuccess: 'Quota pool updated',
    deleteSuccess: 'Quota pool deleted',
    probeSuccess: 'Quota probe completed',
    loadFailed: 'Failed to load quota pools',
    saveFailed: 'Failed to save quota pool',
    deleteFailed: 'Failed to delete quota pool',
    probeFailed: 'Quota probe failed',
    probeAction: 'Probe now',
    manualProbeUnavailable: 'Manual pools do not support probing',
    remaining: 'Remaining',
    totalUsage: 'Total',
    probedValue: 'From upstream probe',
    lastProbe: 'Probe',
    unlimited: 'Unlimited',
    noEndpoint: 'No endpoint',
    selectAccount: 'Select a source account',
    noMatchingAccounts: 'No accounts are available for this platform',
    keepExistingKey: 'Leave blank to keep the existing key',
    enabledHint: 'Disabled pools are excluded from shared quota scheduling and automatic probes.',
    platforms: {
      anthropic: 'Anthropic',
      openai: 'OpenAI',
      gemini: 'Gemini',
      antigravity: 'Antigravity',
      grok: 'Grok'
    },
    columns: {
      name: 'Name',
      platform: 'Platform',
      source: 'Probe credentials',
      quota: 'Quota and usage',
      status: 'Status',
      accounts: 'Accounts',
      updatedAt: 'Updated',
      actions: 'Actions'
    },
    fields: {
      name: 'Pool name',
      platform: 'Platform',
      quotaSource: 'Quota source',
      credentialSource: 'Probe credential source',
      sourceAccount: 'Source account',
      probeBaseUrl: 'Standalone probe URL',
      probeApiKey: 'Standalone API key',
      totalLimit: 'Total limit',
      enabled: 'Enable quota pool'
    },
    credentialSources: {
      account: 'Use an existing account',
      standalone: 'Standalone URL and key'
    },
    quotaSources: {
      manual: 'Manual',
      auto: 'Automatic'
    },
    quotaSourceHints: {
      manual: 'Use limits entered by an administrator',
      auto: 'Read the current remaining balance from the upstream quota endpoint'
    },
    probeStatuses: {
      unknown: 'Not probed',
      manual: 'Manual',
      ok: 'Healthy',
      failed: 'Failed'
    },
    validation: {
      nameRequired: 'Enter a quota pool name',
      accountRequired: 'Select a source account',
      endpointRequired: 'Enter a standalone probe URL',
      apiKeyRequired: 'Enter a standalone API key',
      nonNegativeLimits: 'Quota limits cannot be negative'
    },
    groupSummary: {
      noPool: 'No pool',
      tooltip: 'Group total remaining {total}'
    }
  }
}
