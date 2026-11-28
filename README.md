# CPA 用量统计

适用于 CLIProxyAPI 的中文用量统计插件。当前版本为 `0.1.46-team.3`。

## 界面预览

截图使用虚构成员、账号和额度。

![组内用量，可查看成员占比、共享额度和密钥明细](docs/preview/team-usage.webp)

![账号用量，包含账号池、服务商总览和用量趋势](docs/preview/account-usage.webp)

## 组内用量

安装插件后，在 CLIProxyAPI 管理端的侧栏「插件」区展开「CPA 用量统计」，再打开「组内用量」。已有的「账号用量」入口仍可使用。拥有管理端访问权限的人都可以看全组用量。点击成员可以筛选密钥明细。管理端没有保存登录状态时，页面会提示输入管理密钥。

圆环图按所选时段内、经 Codex 账号池处理的请求记录分配用量占比。同一成员可以对应多把客户端调用密钥，未配置的密钥归入「未归属」。顶部「共享账号额度」沿用管理端的只读查询，显示套餐、续期时间、点数余额、主动重置机会和当前限额。切换时段时保留额度卡。查询暂时不可用时，用仍有效的本地限额记录补充显示。

### 配置成员对应关系

在「密钥用量」中打开「编辑成员」，可为已记录的密钥填写显示名和备注，也可批量改名。保存后，历史用量按新的对应关系显示。

如需预先配置还未使用的密钥，在插件数据目录创建 `team-members.json`。默认路径为 `~/.cli-proxy-api/plugins/codex-token-usage/team-members.json`。设置 `CPA_TOKEN_USAGE_DIR` 时用该目录。文件由 CLIProxyAPI 的运行用户读取，Linux 和 macOS 上建议权限为 `0600`。以下内容使用虚构密钥和名称。

```json
{
  "fixture-client-key-01": {"member": "成员甲", "label": "电脑"},
  "fixture-client-key-02": {"member": "成员甲", "label": "笔记本"},
  "fixture-client-key-03": {"member": "成员乙"}
}
```

用完整的**客户端调用密钥**做左侧索引。 `member` 为显示名。相同显示名的记录会合并。 `label` 可选，用于区分同一成员的多把密钥。页面只呈现显示名、标签和脱敏后的密钥。配置文件应保留在服务端数据目录。原子替换配置文件后，点「更新数据」即可按新的对应关系归并历史记录。

### 安装组内版

从[发布页](https://github.com/learner20230724/codex-token-usage/releases)下载与 CLIProxyAPI 主机系统和架构匹配的压缩包，按[下文安装步骤](#手动安装)放入原插件所在目录。升级时沿用同一个插件标识和用量数据库。替换前备份旧插件文件，重启 CLIProxyAPI 让新版本生效。首次先在测试实例验证。

## 功能

- **账号用量**显示 Codex 和 xAI 账号的用量、缓存命中率、请求状态和最近额度。支持搜索、排序和分页。
- **服务商总览**按接入点汇总用量、费用估算、模型、密钥和请求。每个接入点可设置共享月预算。
- **按密钥统计**支持 CLIProxyAPI 第 8 版的 `api-keys.codex` 和旧版 `codex-api-key`。匹配不到具体凭据的调用会计入服务商汇总。
- **额度和账号状态**支持限流自动禁用、到期恢复、失效凭据管理以及疑似站外用量提示。xAI 另有免费额度耗尽、短期限流和权限拒绝状态。
- **认证文件导入**支持从 ChatGPT 会话、sub2api、9router、Codex、AxonHub、Codex-Manager 等来源转换。先识别并预览，再处理同名冲突和缺少刷新凭据的提示。
- **日志导出**提供中文表格和可供程序读取的结构化数据。费用估算使用公开的 LiteLLM 模型价格表，插件内置备用价格。
- **可选调度**支持会话固定账号及按套餐保护并发与近期用量。未绑定账号时遵循网关的路由策略。

## 手动安装

从发布页下载与 CLIProxyAPI 主机系统和架构匹配的压缩包，把动态库放到插件目录。

```text
plugins/linux/amd64/codex-token-usage.so
plugins/windows/amd64/codex-token-usage.dll
plugins/darwin/arm64/codex-token-usage.dylib
```

替换插件文件后重启 CLIProxyAPI。

## 配置

在 CLIProxyAPI 的配置文件中设置 `plugins.configs.codex-token-usage`。示例：

```yaml
plugins:
  enabled: true
  configs:
    codex-token-usage:
      enabled: true
      priority: 120

      开启定时额度触发（不建议账号多的情况下开启）: false
      触发间隔分钟: 10
      触发模式: 探测请求
      最大并发账号数: 1
      单账号超时秒数: 20
      单账号最小冷却分钟: 10

      同一会话优先使用同一账号: true
      自动更新模型价格表: true
      模型价格更新间隔小时: 6
      模型价格表地址: https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json
      模型价格更新超时秒数: 20

      用量保留天数: 90
      额度触发记录保留天数: 30
      请求明细保留天数: 30
      后台预计算模式: 按需更新
      用量汇总缓存有效秒数: 30
      后台状态维护间隔秒数: 180
      活跃统计时段保留秒数: 120

      provider_budgets_usd:
        "Codex · My Endpoint": 100.00

      开启账号保护调度（可能会影响缓存）: false
      免费版并发上限: 2
      Plus 并发上限: 5
      基础教育版并发上限: 5
      团队版并发上限: 5
      Pro 并发上限: 10
      免费版五分钟词元上限: 2000000
      Plus 五分钟词元上限: 8000000
      基础教育版五分钟词元上限: 8000000
      团队版五分钟词元上限: 8000000
      Pro 五分钟词元上限: 12000000
      账号保护用量周期秒数: 300
      账号保护预约超时秒数: 900
```

也可以使用旧版英文配置键。

```yaml
quota_trigger_enabled: false
quota_trigger_interval_minutes: 10
quota_trigger_mode: probe
quota_trigger_max_concurrency: 1
quota_trigger_timeout_seconds: 20
quota_trigger_min_account_cooldown_minutes: 10
scheduler_session_affinity_enabled: true
model_price_auto_update_enabled: true
model_price_update_interval_hours: 6
model_price_update_url: https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json
model_price_update_timeout_seconds: 20
usage_retention_days: 90
quota_trigger_retention_days: 30
request_detail_retention_days: 30
account_protection_enabled: false
account_protection_free_concurrency: 2
account_protection_plus_concurrency: 5
account_protection_k12_concurrency: 5
account_protection_team_concurrency: 5
account_protection_pro_concurrency: 10
account_protection_free_token_limit: 2000000
account_protection_plus_token_limit: 8000000
account_protection_k12_token_limit: 8000000
account_protection_team_token_limit: 8000000
account_protection_pro_token_limit: 12000000
account_protection_token_window_seconds: 300
account_protection_reservation_ttl_seconds: 900
```

新版配置面板使用中文字段。旧版中文配置键和英文配置键仍可读取。对同一个设置同时填写新旧键时，新版中文键优先。配置模式「按需更新」对应 `active_dirty`，「完整更新」对应 `legacy`。

定时额度触发默认关闭。启用后会发送最小模型请求，消耗少量实际额度。收到 401、402 或重复 403 时会更新账号状态，收到 429 时会临时禁用账号。已受限的账号会在冷却后重新检查。旧版 `quota` 触发模式会按探测请求执行。

## 服务商用量与预算

- 服务商报表接口为 `GET /v0/management/plugins/codex-token-usage/provider-report?provider=<服务商标识>&window=24h&model_page=1&recent_page=1`。使用汇总接口返回的服务商标识。报表包含汇总、状态、趋势、模型、最近请求、分页和预算。
- 在接入点页面设置共享预算，或编辑 `provider_budgets_usd`。在页面清空金额会移除预算。预算按服务端所在时区的自然月计算，达到 80% 会显示接近预算，达到 100% 会标记预算已到。
- 费用按当前模型价格及保留的用量记录估算，未定价词元单独列出。若要覆盖整个自然月，用量记录至少保留 31 天。
- 服务商额度来自最近一次明确报告的上游观测，显示剩余或已用比例与采集、刷新时间。接口的 `expires_at` 是有效截止时间，优先使用上游刷新时间。上游未提供时，有效期为采集后 24 小时。过期记录可用于回看。
- 管理端下载的表格使用中文列名。直接调用导出接口时，可用 `locale=zh-CN` 选择中文表格。结构化数据保留固定字段名。

## 一次性启动额度

该功能与定时触发独立。开启前先核对选中账号的额度状态。

1. **预览。** 读取各个账号的额度，可区分同一邮箱下的不同凭据。默认要求账号已启用、尚未过期，并且已报告的额度都处于刚恢复的状态。上游明确表示某项额度不存在时，按其余已报告额度判断。
2. **核对。** 每项额度显示上游提供的周期、剩余时间、使用量和刷新时间。有矛盾、用量、缩短的倒计时或缺少关键信息时，按页面状态决定是否可执行。
3. **确认。** 勾选账号并确认后，逐个重查账号和额度，每个选中账号发送一次最小真实模型请求。这个请求会消耗少量实际额度。强制恢复模式只放宽刚恢复状态的判断，仍要求明确选中账号、凭据有效、身份可靠且额度可读取。
4. **查结果。** 状态包括验证成功、部分验证、未获得成功模型响应、已发送但验证结果未知和跳过。判定依据包括用量增加或倒计时缩短。部分验证和结果未知时不会自动重试。

插件按账号和额度周期记录执行结果。下一次可执行周期需要此前周期已结束，或有明确记录显示额度从已使用变为全部恢复。预览和执行记录保存在插件数据库中。

管理接口均要求管理端认证。

```text
POST /v0/management/plugins/codex-token-usage/quota-activation/preview
GET  /v0/management/plugins/codex-token-usage/quota-activation/preview?id=<预览编号>
POST /v0/management/plugins/codex-token-usage/quota-activation/run
GET  /v0/management/plugins/codex-token-usage/quota-activation/run?id=<执行编号>
```

预览请求示例：

```json
{"force": false, "auth_indexes": []}
```

预览完成后，将预览编号、有效期内的一次性确认凭据和选中的认证索引提交给执行接口。一个周期的定时触发与一次性执行会互斥。停用插件可停止后续操作。已成功发送的请求无法撤回。

## 模型价格与文件位置

默认从 LiteLLM 下载完整价格表。

```text
https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json
```

| 文件或设置 | 用途 |
| --- | --- |
| `~/.cli-proxy-api/plugins/codex-token-usage/usage.db` | 用量记录和状态 |
| `~/.cli-proxy-api/plugins/codex-token-usage/model_prices.cache` | 下载的模型价格缓存。旧版 `model_prices.json` 会自动迁移 |
| `team-members.json` | 放在插件数据目录的成员对应配置 |
| `CPA_TOKEN_USAGE_DIR` | 指定插件数据目录 |
| `CPA_MODEL_PRICE_FILE` | 单独指定模型价格缓存路径 |
| `CPA_CONFIG_PATH` 或旧版 `CPA_CONFIG_FILE` | 指定 CLIProxyAPI 配置路径。否则优先使用进程传入的 `-config` 或 `--config` |

未指定配置路径时，插件会查找工作目录和 `~/.cli-proxy-api` 下的 `config.yaml`。

## 数据保护

- 用量页面和导出中的调用密钥为脱敏值，例如 `sk-****abcd`。原始调用密钥只在服务端用于归并。
- 插件用量数据库和成员配置须由管理员保护。类 Unix 系统上，新建插件数据目录的权限为 `0700`，数据库、附属文件及修复备份为 `0600`。
- 额度读取使用的登录凭据只在服务端使用。页面、提示和导出仅展示统计和状态。
- 导出表格会处理可能被表格软件当作公式的文本。用量写入失败与写入后的状态更新失败分别记录在 `diagnostics.database.ingestion`。

## 构建与发布

```bash
go test ./...
bash ./build.sh
bash ./package-release.sh dist
```

发布包按下列格式命名，发布页同时提供 `checksums.txt`。

```text
codex-token-usage_0.1.46-team.3_linux_amd64.zip
codex-token-usage_0.1.46-team.3_linux_arm64.zip
codex-token-usage_0.1.46-team.3_windows_amd64.zip
codex-token-usage_0.1.46-team.3_darwin_amd64.zip
codex-token-usage_0.1.46-team.3_darwin_arm64.zip
```

## 常见问题

- **未注册或未生效。** 核对插件平台、架构和安装目录，替换后重启 CLIProxyAPI。
- **401。** 认证凭据已失效，更新或删除对应认证文件后可解除状态。
- **402。** 在服务商后台或日志中核对计费或工作区状态。
- **429。** 账号暂时被禁用，等待上游额度刷新后恢复。
- **接入点未列出。** 核对网关配置中的接入点，再刷新报表。若诊断显示配置缺失、不可读或格式无效，将 `CPA_CONFIG_PATH` 指向与网关启动参数一致的配置文件。
- **费用缺少价格。** 检查模型价格缓存和价格更新状态。
