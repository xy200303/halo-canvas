# Go 后端工程约定（`backend/`）

- Go 模块名为 `halo-canvas`，项目内部导入统一写作 `halo-canvas/internal/...`（不写 `github.com` 仓库前缀），第三方库保留原路径。
- 全栈实体主键、预冻结单号（`hold_id`）、结算队列事件号与请求号统一使用 `internal/shared/uuidv7` 生成无前缀标准 36 字符 RFC 9562 UUIDv7。
- **顶层与领域内 MVC 隔离（由 `internal/router/domain_layout_test.go` AST 门禁强制检查）**：
  - `cmd/server` 仅负责进程启动与退出信号；`internal/bootstrap` 负责显式装配 `model -> service -> controller -> router` 及后台 `worker` 启停（禁止 `init()` 注册与构造函数内起协程）。
  - `internal/module/<域>/` 按职责使用 `contract/`、`controller/`、`dto/`、`service/`、`model/`（按需增加 `client/`、`worker/`、`provider/`），无职责不建空目录，领域根目录不放实现代码。
  - **跨域零耦合**：任何业务域只能导入其他域的 `contract` 包；禁止跨模块查表或共享 ORM 模型。
  - **SQL 仅限 `model/`**：只有 `<域>/model` 可以导入 `gorm.io/*`、`database/sql`、`internal/infrastructure/database` 或包含业务 SQL 语句；`service` 在本包定义存储小接口由 `model` 实现注入，严禁向 `service` 或 `controller` 暴露 `*gorm.DB`。
  - **HTTP 仅限 `controller/`**：只有 `<域>/controller` 可以导入 `gin` 与 `internal/middleware`；`controller/routes.go` 声明路由并挂载 `opregistry` 权限常量，处理函数使用 `middleware.Actor(c)` 提取已验证身份并转换 `dto`；`service` 不导入 `gin` 或 `dto`。
- **网关与计费契约**：
  - `gateway` 统一管理上游渠道、六模态模型目录、全局与分类加价倍率、外部公开/New API 报价同步预览及 `/gw/*` 原生协议透传；厂商官方 Go SDK 仅限在 `gateway/provider` 内使用。
  - `billing` 统一管理 `NUMERIC(20,6)` 单钱包（`balance >= frozen >= 0`，`available = balance - frozen`）、会员订阅有限期数赠送、ZPay/支付宝/微信在线收银台，以及 `PreCharge -> BeginDispatch -> 持久化队列 Settle` 两阶段计费与链式流水对账（`balance_before + amount = balance_after`）。严禁使用浮点数算钱，严禁缺失上游用量时估算扣款。
- 提交前必须通过：`go vet ./...`、`go test ./...`、`go build ./cmd/server`。
