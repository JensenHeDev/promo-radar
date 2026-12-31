# 数据采集与筛选机制

[English](data-pipeline.md) · **简体中文** · [项目首页](../README.zh-CN.md) · [开发指南](development.zh-CN.md)

可按[扫描协调器](../internal/server/scan.go)、[来源适配](../internal/crawler/source.go)、[规则引擎](../internal/filter/filter.go)和[去重逻辑](../internal/crawler/merge.go)追踪一条线报。手动导入复用相同的资格判断。

```mermaid
flowchart TD
  Scan --> Lists[Forum lists]
  Lists --> IDs[Skip known thread IDs]
  IDs --> Titles[Evaluate title]
  Titles --> Detail[Optional detail and re-evaluation]
  Paste[Paste or inbox] --> Split[Split chat blocks]
  Split --> Local[Local rules]
  Detail --> AI[Optional AI review]
  Local --> AI
  AI --> Merge[Merge with latest history]
  Merge --> Save[Save changed rows]
```

## 采集预算

- `kanong` 与 `qinfeng` 并发执行。整体采集预算 90 秒，每个来源 85 秒。结果按注册顺序合并，避免网络返回顺序决定主来源。单个来源失败不影响其他来源返回。对外仅提供来源标识和有限的错误类别或 HTTP 状态。
- 无历史的板块读取首页。增量扫描最多四页，整页未出现新帖时停止。遇到单个置顶旧帖仍继续。清风热门榜取前 15 条。原始帖子 ID 和已合并的来源 ID 都参与历史判断。
- [HTTP 请求](../internal/crawler/http.go)的客户端超时为 9 秒，HTML 上限 3 MiB。列表最多重试两次，详情一次。408、429 和 5xx 等属于暂时失败。Retry-After 超过 8 秒时停止重试该响应。来源上下文可能更早到期。
- 每次论坛采集跨板块共享 40 次详情尝试。候选需同站，且通过标题初筛或标题很短（最多 6 个字符）。补全后再次评估。后续超时时可保留先前取得的标题。手动补抓独立运行，最多 4 个工作协程，上下文限时 60 秒。

## 输入和分类

粘贴内容默认由 `SplitChatPaste` 拆分。收件箱遍历跳过符号链接和 `_processed`，读取文本与 Markdown，在合并及保存步骤之后移动已处理文件。归档失败时数据可能已经保存。粘贴导入可对新增命中发送通知，收件箱处理器没有调用这一步。

1. 规范化标题和正文，识别银行、平台、地区、安卓限制、周期、可能的领取路径及截止时间。[constraints.go](../internal/filter/constraints.go) 负责日期和账户限制。
2. 提取预估优惠额。`满100减20` 中 100 是门槛，20 是优惠。日期、百分比和交易门槛容易与金额混淆。未知金额与零不同，最低金额筛选只排除已知且低于门槛的值。
3. 依次处理屏蔽词、设备限制、求助或水帖、纯购物信息。银行活动先筛银行再看开户地区，最后对同一张卡判断账户类型。上海借记卡与北京信用卡不能拼成上海信用卡资格。明确排除的卡种和冲突条件也会影响判断。
4. 平台活动结合已开通平台和地区判断，通用现金或话费活动另有分支。查看 `reasons`、`warnings` 与 `unheld_reason_tag` 排查原因。

| 判定值 | 含义 |
| --- | --- |
| `matched` | 现有信息支持参与，仍须核实活动条款。 |
| `maybe` | 需要核实，例如持卡类型不明确。 |
| `unheld` | 卡包中缺少相应银行或开户地区的卡。 |
| `filtered` | 被规则排除，或缺少明确活动线索。 |

判定与分类分别存储。常规分类为 `bank`、`vx`、`cash_alipay` 和 `other`。界面优先将未持卡与已过滤条目分开，再按普通分类筛选。

## 精筛与提交

主动开启并配置 AI 后，已过滤项目跳过精筛。提示内容含设备、常驻地区、银行/开户地/卡种、最低金额、标题和最多 500 个正文字符。使用所配置的 OpenAI 兼容聊天接口，客户端超时 12 秒。未持卡不能被提升为命中，尚有警告也不能直接提升为明确匹配。修正后的金额低于门槛可能被过滤。请求失败时仍保留本地结果。

扫描提交时在写锁内重新读取历史和配置。卡包或相关规则改变则本地重新评估，不重复请求模型。稳定 ID 和 `also_seen_ids` 可跨日匹配。其他候选按采集日、银行、地区、平台、金额、截止时间及标题数字分组。标题和正文完全相同可以合并。跨来源的规范化标题还需满足长度、银行或平台及条款兼容条件。合并可补充来源、图片、正文与领取路径。补齐正文后判定可能改变。

手动导入会生成新 ID。同一分组内重复粘贴相同文本可能被去重，不能据此假设任意重试均幂等。新增命中还会检查过期时间、推送状态与最低金额。成功回执与最新记录合并以保留并发改动。另见[存储](storage.zh-CN.md)和[来源回归测试](../internal/crawler/regression_test.go)。
