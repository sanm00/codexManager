# cxm 自动化接口 v1

```bash
cxm --version --json
cxm accounts --json
cxm ps --json
cxm ps "$INSTANCE_ID" --json
cxm stop "$INSTANCE_ID" --json
```

## 管理命令

`--version`、`init`、`add`、`accounts`、`use`、`remove`、`ps`、`stop` 支持 `--json`。标准输出为一个对象。退出码 0 表示成功，1 表示管理错误。失败时 data 为 null，按 error.code 分派。下面是空列表示例。

```json
{"schema_version":1,"command":"ps","data":{"running":0,"max_concurrency":6,"available":6,"instances":[]},"error":null}
```

- accounts 提供 default_account、running、max_concurrency、available、accounts。各账号有 name、default、enabled、auth_file、busy、running、max_concurrency、available。busy 表示登录或退出互斥。available 已考虑全局上限、账号上限、启用和互斥状态。多个账号共享全局名额，不应累加。容量仅供参考，实际启动会再次加锁检查。auth_file 只检查文件，登录状态用 `cxm login NAME -- status`。
- ps 支持 PID、完整实例 ID 或唯一 ID 前缀。传入筛选条件后，instances 只包含匹配项，全局计数保持不变。实例提供 id、task_id、pid、manager_pid、account、mode、work_dir、started_at、status、orphan。工作目录为启动目录。请设置子进程 cwd，不要依赖 Codex 的 -C 推断管理器目录。
- stop 优先传完整 ID。前缀至少 6 位；短纯数字 ID 用 `id:123456` 消除 PID 歧义。仅停止经确认的受管直接子进程。孤儿进程需要人工核验。remove 必须传入账号和 --yes，默认保留本地数据。--purge 永久删除数据。
- 非交互调用不要等待终端选择。login、logout 保留原生认证流程。

## 启动与事件

```bash
umask 077
CXM_TASK_ID=issue-101 CXM_EVENT_FD=3 cxm exec -a work -- --json "Review changes" 3>events.jsonl
```

`--` 后的参数交给 Codex。stdout 保留原生输出，stderr 仅用于诊断。管理器不会主动记录提示词或凭据。Codex 自己的输出可能包含项目数据，请勿公开日志。

任务 ID 可选，使用 1 到 64 个 ASCII 字母、数字、横杠或下划线，首字符为字母或数字。外部任务 ID 仅用于关联，可重复。事件描述符必须为已打开的可写 FD（至少 3）。Go 可用 cmd.ExtraFiles 传入管道写端。父进程启动后关闭自己持有的写端并持续读取事件。两项环境变量均不传入 Codex。

每行一个 JSON 对象，包含 schema_version 和 event。started 在进程登记后发出，含 ps 实例字段。exited 含 id、task_id、exit_code。启动失败返回 error 事件，按 error.code 处理。Codex 自身的退出码直接透传，信号退出为 128 加信号编号。事件通道不可用或管理器崩溃时要结合退出状态和 ps 重新核对。

| 错误码 | 建议处理 |
|---|---|
| invalid_argument、confirmation_required、canceled | 检查参数和操作确认 |
| config_not_found、config_invalid | 初始化或检查配置 |
| account_not_found、account_disabled、account_exists | 核对账号名称和状态 |
| account_busy、account_limit_reached、global_limit_reached | 等待互斥操作结束或名额释放 |
| codex_not_found、launch_failed | 检查可执行文件及权限 |
| instance_not_found、instance_ambiguous | 刷新实例并使用完整 ID |
| instance_orphaned、stop_timeout、internal_error | 核验实际状态，避免盲目重试 |
