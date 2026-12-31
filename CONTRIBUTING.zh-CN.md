# 参与贡献

[English](CONTRIBUTING.md) · **简体中文** · [项目首页](README.zh-CN.md) · [开发指南](docs/development.zh-CN.md)

## 从可复现的用例开始

使用独立分支与临时工作目录，按[开发指南](docs/development.zh-CN.md)建立基线。反馈问题时提供提交版本、平台、浏览器、界面语言、复现步骤、预期和实际表现。使用简短虚构样例。不要附上个人数据、私人来源设置、凭据、Cookie、日志和备份。

## 扩展项目

- **翻译**　在[英文](static/locale-en.js)和[简体中文](static/locale-zh-CN.js)中增加相同的语义键和命名占位符。英文数组按单数、复数排列。计数使用 `t("deals.count", { count: n })`。选项显示文案与提交值分离。使用会转义的 `h` 模板或 `textContent`，切勿把翻译或外部字符串作为原始 HTML 插入。增加新语言时同步修改语言解析、偏好校验、选择器、格式化、脚本顺序、VM 加载器和测试。
- **来源**　实现 [Source](internal/crawler/source.go)，提供稳定名称并响应取消信号。在 `Sources()` 注册，用合成 HTML 覆盖列表与详情解析，检查同站访问、ID 前缀、补抓和来源控件。保留部分结果，对外提供有限的诊断信息。禁止提交真实抓取记录或站点私密配置。
- **规则**　在 [internal/filter](internal/filter) 中先构造最小正反例，检查金额、地区、排除条件和警告。同一活动的资格必须由同一张卡满足。新增系统说明时同步补齐英文解释。修改去重后重跑[采集回归用例](internal/crawler/regression_test.go)。
- **持久化与 API**　保留 ID、旧 JSON 结构和扩展字段，补充往返读写样例、失败路径及对应 [API 文档](docs/api.zh-CN.md)。根据是否需要修改数据选择正确的存储方法。

## 提交合并请求前

运行开发指南中的检查与新构建程序集成测试。界面变更覆盖双语和窄屏。同步修改相关中英文档与未发布更新记录。核对 `git diff --cached`，执行 `git diff --cached --check`，仅提交本次相关文件。说明验证结果、未覆盖项与迁移影响。贡献内容遵循 [MIT 许可证](LICENSE)。
