# 本仓库相对上游的功能差异

## 文档目的

本文是 `yefengr/sub2api` 相对官方上游 `Wei-Shaw/sub2api` 的当前差异清单。
它记录仍需要在上游同步、合并冲突和回归验证时重点保护的稳定能力，不记录普通上游修复、临时调试、生成文件或环境密钥。

## 核对快照

| 项目 | 当前值 |
| --- | --- |
| 官方上游 | `https://github.com/Wei-Shaw/sub2api` |
| 本仓库远端 | `https://github.com/yefengr/sub2api` |
| 官方上游引用 | `upstream/main` @ `b8c0c00091ee62b69be71f7643e1ecd4c4ba6e67`（2026-08-07 20:20，Asia/Shanghai） |
| 本地主线 | `main` @ `83925c70b380640c2e0264676d32efe35ebbdb6f`（2026-08-07 20:27，Asia/Shanghai） |
| 共同祖先 | `00b8596176809906993169c283671811ad04f58d` |
| 提交分叉 | 上游领先 33 个提交（其中 19 个非合并提交），本地领先 4 个提交 |
| 本地工作区 | 没有业务文件改动；仅有未跟踪的任务、工具和验收环境文件，不计入功能差异 |

`origin/main` 不是当前上游基线。它相对 `upstream/main` 落后 97 个提交、另有 4 个本地补丁；同步或判断自定义功能时应以 `upstream/main` 为准。

## 当前本地独有能力

### 1. 分组级上游额度与倍率预警

- **状态**：已提交，本地独有。
- **引入提交**：`b6c579519`；后续文案调整为 `97a1b9e5b`。
- **用户入口**：管理后台的分组管理操作列，独立弹窗配置。
- **行为**：复用现有 Ops 告警规则、事件、冷却、邮件收件人和历史记录，新增两类分组指标：
  - `upstream_group_remaining_quota`：分组可用上游额度；
  - `upstream_group_rate_above_ratio`：分组账号上游倍率超过阈值的比例。
- **数据口径**：优先使用新额度池汇总；没有额度池汇总时，读取新鲜的上游 billing 探测快照，并在上游响应没有余额字段时回退到账号已有本地额度字段。
- **主要消费者**：
  - `backend/internal/service/ops_upstream_group_metrics.go`
  - `backend/internal/service/ops_alert_evaluator_service.go`
  - `backend/internal/handler/admin/ops_upstream_group_alert_handler.go`
  - `frontend/src/components/admin/group/GroupUpstreamAlertModal.vue`
- **边界**：这是监控和告警能力，不改变下游用户价格；真实 SMTP 投递和生产调度不由本差异清单证明。

### 2. 上游余额与可用性自动同步

- **状态**：已提交，本地独有。
- **引入提交**：`c580ba1f1`。
- **行为**：在既有上游 billing probe 中访问 `/v1/usage`，解析并保存 USD 口径的：
  - API Key 额度（`api_key_quota`）；
  - 订阅额度（`subscription`，可表示不限额）；
  - 钱包余额（`wallet`）。
- **用户入口**：账号管理中的上游可用性展示，显示余额模式、剩余额度和探测是否过期。
- **主要消费者**：
  - `backend/internal/service/upstream_billing_availability.go`
  - `backend/internal/service/upstream_billing_probe.go`
  - `frontend/src/components/account/UpstreamAvailabilityCell.vue`
- **边界**：该能力是上游状态同步和展示，不自动设置下游倍率、不自动重定价，也不把上游声明值视为已验证的真实扣费结果。

### 3. 共享上游额度池管理与调度监控

- **状态**：已提交，本地独有。
- **引入提交**：`83925c70b`。
- **数据模型**：新增 `upstream_quota_pools`，账号通过 `accounts.quota_pool_id` 最多绑定一个额度池；迁移为 `194_upstream_quota_pools.sql` 和 `195_simplify_upstream_quota_pools.sql`。
- **额度来源**：
  - `manual`：后台维护总额度，按已计费用量扣减；
  - `auto`：通过来源账号或独立地址与 API Key 调用上游额度接口，自动更新剩余额度。
- **自动探测**：额度池服务每 10 分钟扫描启用的自动额度池，并使用共享 leader lock 保证多实例只由一个实例执行探测。
- **调度和计费**：
  - 额度池耗尽时阻止新的调度；自动探测快照过期时按当前实现 fail-open；
  - 计费路径在事务中增加共享额度池用量，额度不足返回 `QUOTA_POOL_EXHAUSTED`；
  - 分组管理显示额度池数量、未绑定账号数量和总剩余额度摘要。
- **管理入口和接口**：
  - 前端 `/admin/quota-pools` 提供创建、编辑、删除和立即探测；
  - 账号编辑可绑定或解除额度池；
  - 后端提供 `/admin/quota-pools` CRUD、探测、账号绑定和分组额度摘要接口。
- **主要消费者**：
  - `backend/internal/service/quota_pool.go`
  - `backend/internal/service/quota_pool_runner.go`
  - `backend/internal/repository/quota_pool_repo.go`
  - `backend/internal/service/gateway_scheduling.go`
  - `backend/internal/repository/usage_billing_repo.go`
  - `frontend/src/views/admin/QuotaPoolsView.vue`
  - `frontend/src/components/account/EditAccountModal.vue`
  - `frontend/src/components/common/GroupCapacityBadge.vue`
- **同步风险**：该能力横跨 Ent 生成代码、数据库迁移、调度、计费、后台路由和前端管理页，不能按单文件冲突处理；迁移必须按 `194` 后 `195` 的顺序评估。

## 工程与运维扩展

### 本地 Docker 生产预演部署

- **状态**：已提交，随 `83925c70b` 进入当前主线。
- **入口**：`deploy/local-docker-deploy.sh`。
- **行为**：使用当前工作区构建本地镜像，保留 PostgreSQL、Redis、环境文件和持久化数据；重建应用容器前备份旧镜像和数据库，并验证容器健康状态及 `/health`。
- **主要文件**：`deploy/local-docker-deploy.sh`、`deploy/tests/local-docker-deploy-test.sh`、`deploy/README.md`、`deploy/build_image.sh`。
- **边界**：这是部署验证工具，不是业务功能；目标目录、端口、镜像标签等环境事实不在本文固化。

## `origin/main` 中但当前主线不包含的历史补丁

以下 4 个补丁仍在 `origin/main`，但不属于当前 `HEAD`，不能写成当前已交付能力：

| 提交 | 内容 | 当前判断 |
| --- | --- | --- |
| `26ac7ba8c` | 普通用户首页重构并展示公开服务状态 | 当前主线不包含 |
| `7f5042649` | 旧版本地一键部署脚本 `deploy/deploy-local.sh` | 当前主线改为新的 `deploy/local-docker-deploy.sh` |
| `133fa4a8a` | 首页和监控组件视觉调整 | 当前主线不包含 |
| `d5310d475` | 内置用户使用指南和对应路由 | 当前主线不包含 |

这些补丁需要单独决定是重新移植、放弃，还是等待上游等价实现；不应因为它们存在于 `origin/main` 就认为当前工作副本仍然具有这些能力。

## 上游待同步与冲突热点

当前上游有 33 个本地尚未合入的提交，主要涉及系统日志退避、订阅重置、OAuth/Codex 身份、验证码区域适配、Grok 视频任务、模型广场、计费精度、上游连接超时和支付错误处理。

与本地自定义提交直接重叠的文件包括：

- `backend/internal/service/account.go`
- `backend/internal/service/usage_billing.go`
- `frontend/src/i18n/locales/en/admin/settings.ts`
- `frontend/src/i18n/locales/zh/admin/settings.ts`
- `frontend/src/types/index.ts`

这组文件应在上游同步前后优先做行为级 diff 和针对性回归，不要只根据冲突标记判断是否安全。

## 维护规则

1. 新增自定义功能时，先在本文件增加一条能力记录，再实现或提交代码。
2. 每条记录至少包含用户可见行为、数据或配置影响、主要消费者、测试范围、引入提交和上游状态。
3. 上游同步后更新“核对快照”和“上游待同步与冲突热点”；不要把普通上游修复登记为自定义功能。
4. 上游出现等价实现后，保留历史提交号并将状态改为“已由上游吸收”，同时记录替代提交或版本。
5. 不在本文记录密钥、账号、部署主机路径、临时日志和生成文件。
