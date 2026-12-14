# agent-go

一个用 Go 从零实现的多会话 Agent。模型可以直接回答，也可以调用计算器、搜索模拟资料或管理待办。网页能展开每次工具调用，查看模型传入的参数和工具返回的结果。

[快速开始](#快速开始) · [系统设计](#系统设计) · [Memory 召回与压缩](#memory-召回与压缩) · [测试](#测试) · [架构题回答](docs/design-question.md)

## 项目演示

读书会场地费 480 元，茶点费 216 元，12 人平摊，每人 58 元。接着只问「如果再来 3 个人，费用不变呢？」模型从上一轮取回费用和人数，调用计算器得到每人 **46.40 元**。

![桌面端的两轮预算对话，展开的计算器显示表达式和结果](docs/images/desktop.png)

移动端可以从示例开始，也可以直接输入任务。右图中，模型分三次写入待办，下一轮再调用工具查询清单。

<p align="center">
  <img src="docs/images/welcome.png" width="34%" alt="移动端新建会话和示例问题">
  &nbsp;&nbsp;
  <img src="docs/images/mobile.png" width="34%" alt="移动端添加三项待办并追问清单">
</p>

截图来自真实模型会话。搜索工具使用本地模拟知识库，不提供实时联网搜索。

## 快速开始

准备 Go 1.25 或更高版本，以及支持非流式 Chat Completions 和原生工具调用的模型。Web 静态资源由 Go 嵌入，无需单独构建前端。以下两种配置方式任选一种。

```bash
git clone https://github.com/bdbd2yy/agent-go.git
cd agent-go
```

### 方式一 · 环境变量

将示例地址和模型名替换为服务商提供的值，在项目根目录使用 Bash 运行以下命令。接口地址必须包含完整路径，例如 `https://example.org/v1/chat/completions`。远程服务使用 HTTPS，回环地址支持 HTTP。密钥通过隐藏输入传入。

```bash
(
  export LLM_ENDPOINT="https://example.org/v1/chat/completions"
  export LLM_MODEL="your-model"
  read -rs -p "API Key（无需鉴权可留空）> " LLM_API_KEY
  printf '\n'
  export LLM_API_KEY
  go run ./cmd/agent
)
```

### 方式二 · 本机配置文件

也可以在仓库外的 `~/.config/agent-go/models.yaml` 配置默认模型。Linux 上若设置了 XDG_CONFIG_HOME 则使用对应目录。配置示例如下。

```yaml
default_model:
  provider: custom
  model: your-model
providers:
  custom:
    base_url: https://example.org/v1
    api_key: ""
```

配置文件中的 base_url 由程序追加 `/chat/completions`。请限制文件为本人可读写。设置任一非空 LLM 环境变量后，程序只读取环境变量，不从文件补充密钥。服务不会自动读取 .env。

```bash
go run ./cmd/agent
```

打开 http://127.0.0.1:8787 。默认数据库为 `live.db`。其他配置见 [.env.example](.env.example)。当前输入、召回的会话历史与工具结果会发给模型服务，请使用测试数据。

服务面向本地单用户，无身份认证，请勿直接暴露到公网。浏览器本地保存会话 ID、标题和轮数，清除站点数据会丢失侧栏索引。

## 系统设计

```mermaid
flowchart LR
    Web[Web 页面] -->|HTTP| Session[会话管理]
    Session <-->|读取与提交快照| DB[(SQLite)]
    Session -->|一次用户输入| Runtime[Agent Runtime]
    Runtime <-->|消息与工具定义| Model[模型接口]
    Runtime <-->|调用与结果| Tools[工具注册表]
    Tools --> Calc[calculator]
    Tools --> Search[search]
    Tools --> Todo[todo]
```

### 一次输入如何执行

1. [会话管理器](internal/session/session.go)读取当前 Session 的历史和待办，为这次输入登记一个 Turn。同一会话只允许一轮运行，并发写入返回 409。不同会话可以同时等待模型。
2. [Runtime](internal/agent/runtime.go)召回历史，将消息与[工具注册表](internal/tool/registry.go)提供的名称、描述、JSON Schema 发给模型。每请求一次模型算一个 Step。
3. [模型客户端](internal/model/client.go)解析最终回答或工具调用。Runtime 校验同批调用 ID，串行执行工具，再用 `tool_call_id` 将结果配回原调用。可修正的工具错误也会回填。日志记录步骤、调用 ID、工具名、耗时和执行状态。
4. 收到最终回答后，管理器将整轮消息和待办副本一起写入 SQLite，并检查版本以防覆盖更新。提交前取消或失败会丢弃副本。提交后响应丢失时，重复请求仍可能重复添加待办，详见[幂等性与重试设计](docs/design-question.md)。

每轮最多请求模型 8 次，每批最多 8 个工具调用。最后一步仍请求工具时终止，不再执行该批工具。单次模型请求限时 45 秒，整轮限时 90 秒。

### 会话操作

| 接口 | 行为 |
| --- | --- |
| `POST /api/sessions/{id}` | 发送 `{"message":"帮我记下周五交报告"}`，成功后返回本轮消息 |
| `GET /api/sessions/{id}` | 读取模型名、已提交的对话和待办，以及正在执行的轮次 |
| `POST /api/sessions/{id}/cancel/{turn}` | 只停止指定轮次，避免旧页面误停下一轮 |
| `POST /api/sessions/{id}/fork` | 从空闲会话复制历史与待办，返回新会话 ID。两边可独立修改 |

打开根地址会新建会话。刷新网页后，客户端读取快照并在运行期间短轮询。关闭页面不取消已接纳的任务，服务进程重启后只能恢复已提交的轮次。网页的「⋯ → 分叉」可用来比较不同追问的效果。

## Memory 召回与压缩

每轮开始时，`Manager.Chat` 从 SQLite 读取该会话的完整历史。`Runtime.Run` 用当前问题调用一次 [recall](internal/agent/memory.go)，同一轮的多次模型请求复用召回结果。

| 顺序 | 放入消息列表的内容 | 选择理由 |
| --- | --- | --- |
| 1 | 固定系统指令 | 说明工具用途，要求将历史摘录当作数据 |
| 2 | 标注为历史的用户消息，按时间顺序组织 | 最近被移出窗口的 8 轮只摘录用户输入与最终回答，每条最多 100 个字符。另按当前问题找至多两条相关的旧用户输入，重合时仅保留命中处附近的片段 |
| 3 | 最近最多 6 个完整 Turn，合计约 16 KB | 保留工具调用与结果配对，支持连续追问 |
| 4 | 当前输入、模型调用和工具结果 | 本轮每一步都追加执行证据，待办内容通过 todo 按需读取 |

例如「项目代号」产生「项目」「目代」「代号」三个相邻字对。`related` 对旧用户输入按重合的不同字对数打分，同分取较新的两条。只有正分才参与召回。扫描成本随旧用户输入总长度线性增长，无需再调用模型。它可能漏掉同义改写，也可能命中无关句子。工具原始输出和模型回答不参与该打分。待办以 SQLite 中的结构化状态为准。

每次请求前，`memory.messages` 按 JSON 序列化后的消息大小检查 48000 字节预算。超出时先去掉历史摘录，再从最早的完整轮次开始移除。若系统指令加当前轮仍放不下，返回 HTTP 413，本轮不提交。该预算不含工具 Schema，也不等于模型 token 上限。数据库仍保留全部已提交历史，快照读写成本随会话增长。

## 测试

```bash
go test -race ./...
go vet ./...
```

自动化测试使用脚本模型和本地模拟服务，无需密钥。覆盖多步调用、参数校验、历史压缩、会话隔离、分叉、取消回滚和数据库重开。

接入真实模型后，可在两个浏览器窗口分别打开根地址。让 A 记下「提交周报」，在 B 查询待办，预期 B 为空。刷新 A 后应能查到原待办。再从 A 分叉，向新会话添加一项，确认原会话清单保持不变。

## 相关文档

- [AI 协作与架构取舍](docs/ai-usage.md)
- [架构设计第四题 · Agent 的幂等性与重试](docs/design-question.md)
