<div align="center">
  <h1>&lt; Packboy ✦ /&gt;</h1>
  <p><strong>开销最小，Agent 最强。</strong></p>
  <p>上下文精简，原生性能，从里到外都开放。</p>
  <p>
    <a href="https://github.com/boytegar/packboy-builder/releases"><img src="https://img.shields.io/github/v/release/boytegar/packboy-builder?style=flat-square" alt="Release"></a>
    <a href="https://boytegar.github.io/packboy-builder/"><img src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-0d9488?style=flat-square" alt="官网"></a>
    <a href="https://boytegar.github.io/packboy-builder/getting-started.html"><img src="https://img.shields.io/badge/%E5%BF%AB%E9%80%9F%E5%BC%80%E5%A7%8B-0d9488?style=flat-square" alt="快速开始"></a>
    <a href="docs/index.md"><img src="https://img.shields.io/badge/%E6%96%87%E6%A1%A3-0d9488?style=flat-square" alt="文档"></a>
    <a href="https://www.producthunt.com/products/pcb?launch=pcb"><img src="https://img.shields.io/badge/Product%20Hunt-da552f?style=flat-square&logo=producthunt&logoColor=white" alt="Product Hunt"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square" alt="License"></a>
  </p>
  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong>
  </p>
  <p>
    <a href="https://boytegar.github.io/packboy-builder/intro.html"><img src="assets/pcb-intro.gif" alt="Packboy Builder 动态简介" width="100%"></a>
  </p>
  <sub><a href="https://boytegar.github.io/packboy-builder/intro.html">打开高清完整版 ↗</a></sub>
  <p>
    ⚡ <strong>~0.01s</strong> 冷启动&nbsp;&nbsp;·&nbsp;&nbsp;📦 <strong>~12 MB</strong> 单文件&nbsp;&nbsp;·&nbsp;&nbsp;🪶 <strong>零</strong>运行时依赖
  </p>
</div>

Packboy Builder 是一个开源的终端 Agent 运行时：一个原生 Go 二进制，不需要 Node.js 或 Python。模型碰到的一切 —— prompt、工具、provider、扩展 —— 都留给你替换。

## 为什么选 Packboy Builder

**三** —— 三个特性，谁也不为谁让路。

**小** —— 你的第一句话之前，只有约 2.3k token 的框架开销；剩下的上下文窗口全留给你的正事。落到磁盘上是一个 12 MB 的二进制、零运行时依赖 —— 笔记本、CI runner、`scratch` 容器，丢进去就能跑。

**快** —— ~0.01s 冷启动，一次完整的工具调用任务端到端 ~3.3s。你等的是模型，不是客户端（[基准测试](#基准测试packboy-builder-vs-claude-code)）。

**开** —— 模型、skills、subagents、MCP servers，想接就接；system prompt、Autopilot 的目标、自我学习的策略，都由你来写；`pcb inspector` 回放任意一次运行。

**小的是开销，不是 Agent 的能力。**

<sub>*关于名字 —— **Packboy Builder**，即 **三**，符号取自 **☰**。语出《道德经》「三生万物」—— 一个运行时即可化身为任意 Agent，并以三步循环运转（推理 → 行动 → 观察）。命令仍是 `pcb`。*</sub>

## 安装

**macOS / Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1 | iex
```

运行 `pcb` 即可开始。首次启动时选择模型，并按提示填入对应 API key。

### 升级

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash -s upgrade
```

```powershell
# Windows (PowerShell)
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1))) upgrade
```

也可以在 TUI 内执行：`pcb update`。

### 卸载

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.sh | bash -s uninstall
```

```powershell
# Windows (PowerShell)
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/boytegar/packboy-builder/main/install.ps1))) uninstall
```

<details>
<summary><b>其他方式</b></summary>

**通过 Go Install（需要 Go 1.25.8+）**

```bash
go install github.com/boytegar/packboy-builder/cmd/pcb@latest
```

**从源码构建**

```bash
git clone https://github.com/boytegar/packboy-builder.git
cd pcb
go build -o pcb ./cmd/pcb
mkdir -p ~/.local/bin && mv pcb ~/.local/bin/
```

**Arch Linux (AUR)**

```bash
yay -S pcb-bin
```

</details>

## 使用

`pcb` 启动交互式 TUI。其余形式都是同一个二进制上的 flag 或子命令。

### 启动

```bash
pcb                          # 交互模式
pcb "解释这个函数"            # 交互模式，启动时提交该提示
pcb --send "消息"            # 交互模式，TUI 就绪后提交
pcb -p "做某件事"             # print 模式（无 TUI），可管道
pcb -c                       # 恢复最近的会话
pcb -r                       # 选择历史会话恢复
```

裸位置消息与 `--send` 都会在启动时提交，区别在于消息怎么传进来。`--send`
是 flag 形式，因此在 `-r <id>` 旁边不会歧义（那里的第一个位置参数会被当作 session ID），且可接管道：
`echo "msg" | pcb --send -`。而裸写 `echo "msg" | pcb` 走的是 print 模式，没有 TUI。

### Flag

| Flag | 作用 |
|---|---|
| `-p, --print <prompt>` | 非交互的 print 模式：输出回复后退出，可与管道 stdin 搭配（`echo "data" \| pcb -p "analyze"`）。与 `--send` 互斥 |
| `-c, --continue` | 恢复最近的会话 |
| `-r, --resume [id]` | 选择历史会话恢复，或直接恢复指定 `<id>` |
| `--send <message>` | TUI 启动后自动提交该消息；`--send -` 从 stdin 读取 |
| `--persona <name>` | 启动时激活指定 persona |
| `--yolo` | 仅本次启动跳过权限检查 —— 不会持久化，下次启动回到默认的询问态 |
| `--plugin-dir <path>` | 从指定目录加载插件 |

### 子命令

| 命令 | 作用 |
|---|---|
| `pcb version [--json]` | 输出版本、构建时间、Go 版本与 commit |
| `pcb update` | 检查并安装新版本 |
| `pcb inspector` | 为当前项目的会话启动本地转录检查器。只读；默认绑定 `127.0.0.1` 的随机端口（`--addr` 固定端口，`--no-open` 不打开浏览器） |
| `pcb agent run` | 无界面运行 agent：`--prompt`、`--name`、`--model`、`--max-steps` |
| `pcb plugin` | `list` · `install <plugin>@<marketplace>` · `uninstall` · `enable` · `disable` · `validate` · `info`（多数支持 `-s/--scope user\|project\|local`） |
| `pcb mcp` | `add` · `add-json` · `edit` · `list` · `get` · `remove`（通过 `-t/--transport` 选 stdio、http 或 sse） |

任意子命令加 `--help` 查看完整 flag。

### 快捷键

| 按键 | 动作 |
|---|---|
| `Enter` | 发送消息 |
| `Alt+Enter` · `Shift+Enter` · `Ctrl+J` | 插入换行 |
| `Up` / `Down` | 翻阅输入历史（有排队消息时进入队列） |
| `Esc` | 停止正在运行的回复 |
| `Shift+Tab` | 切换运行模式（default → read-only → swarm） |
| `Ctrl+T` | 切换 thinking 级别（none · low · medium · high · xhigh） |
| `Alt+T` | 切换任务列表 |
| `Ctrl+O` | 展开当前工具结果 |
| `Ctrl+E` | 全部展开或折叠 |
| `Ctrl+C` | 清空输入；停止回复；新建会话 —— 连按两次退出 |
| `Ctrl+D` | 退出 |
| `Ctrl+L` | 清空对话 |
| `Ctrl+U` | 清空排队的消息 |
| `Ctrl+V` · `Ctrl+Y` | 从剪贴板粘贴图片 |
| `Tab` | 采纳输入框内的提示建议 |

### Slash 命令

在输入框里输入 `/` 即可看到实时列表（支持模糊匹配）。内置命令：

| 命令 | 作用 |
|---|---|
| `/models` | 选择模型、管理 provider 连接 |
| `/new` | 新建会话 —— 持久化并关闭当前会话 |
| `/clear` | 清空对话历史 |
| `/fork` | 将当前对话分叉为新会话 |
| `/resume` | 恢复历史会话 |
| `/name` | 设置或修改当前会话的名称 |
| `/compact` | 压缩对话以减少上下文体积 |
| `/persona`（别名 `/identity`） | 切换当前 persona |
| `/tools` | 启用 / 禁用工具 |
| `/skills` | 管理技能状态 |
| `/agents` | 管理可用 agent |
| `/mcp` | 管理 MCP 服务器 —— add、edit、remove、connect、list |
| `/plugin` | 管理插件 —— list、install、marketplace、enable、disable、info |
| `/reload-plugins` | 重新加载插件，刷新插件提供的技能、agent、MCP 与 hooks |
| `/think` | 设置或循环切换 thinking 级别 |
| `/tokenlimit` | 分别为主 agent 与子 agent 设置输入/输出 token 预算 |
| `/search` | 选择联网搜索后端 |
| `/config` | 配置外观与其他设置 |
| `/init` | 创建 `AGENTS.md`（`--claude` 时创建 `CLAUDE.md`）与 rules |
| `/memory` | 查看与编辑记忆文件，支持 `@import` |
| `/loop` | 定时或一次性提示；管理定时任务 |
| `/goal` | 立下目标，由 autopilot 一直推进到达成（`/goal <text>`、`/goal clear`） |
| `/autopilot` | 配置 autopilot copilot —— steers、system prompt、mission |
| `/evolve` | 配置自我学习（技能与记忆） |
| `/refine` | 回顾轨迹，应用有证据支撑的改动到框架状态 —— prompt、记忆、技能、子 agent 规格 —— 并支持回滚 |
| `/yolo` | 切换跳过权限（`/yolo`、`/yolo on\|off`） |
| `/help` | 显示全部可用命令 |
| `/quit` | 退出（`/exit` 同效） |

除此之外，二进制内还携带一组提示工作流，调用时会展开为结构化指令：`/simplify`、`/plan`、`/graph`，
以及知识图谱系列 `/kg-tutor`、`/kg-scope`、`/kg-schema`、`/kg-extract`、`/kg-relations`、
`/kg-events`、`/kg-fuse`、`/kg-eval`、`/kg-rag`。

`~/.pcb/commands/`、`.pcb/commands/` 或插件的 `commands/` 目录下的命令会加入同一列表，
同名命令会覆盖内置命令。

[`docs/guides/getting-started.md`](docs/guides/getting-started.md) · [slash 命令完整参考](docs/reference/slash-commands.md)

### 配置文件

<details>
<summary><b>凭据</b></summary>

| 服务 | 环境变量 |
|:--------|:---------|
| **Anthropic** (Claude) | `ANTHROPIC_API_KEY` 或 [Vertex AI](https://cloud.google.com/vertex-ai/generative-ai/docs/partner-models/claude) |
| **OpenAI** (GPT, o 系列, Codex) | `OPENAI_API_KEY`，或使用 ChatGPT 订阅（通过 `/models` 登录） |
| **Google** (Gemini) | `GOOGLE_API_KEY` |
| **DeepSeek** (DeepSeek V4) | `DEEPSEEK_API_KEY` |
| **Moonshot** (Kimi) | `MOONSHOT_API_KEY` |
| **Alibaba** (Qwen) | `DASHSCOPE_API_KEY` |
| **MiniMax** | `MINIMAX_API_KEY` |
| **Z.ai** (GLM / GLM Coding Plan) | `BIGMODEL_API_KEY` |
| **SenseNova** | `SENSENOVA_API_KEY` |
| **Mimo** | `MIMO_API_KEY` |
| **Volcengine**（Ark） | `VOLCENGINE_API_KEY` |
| **Ollama** (本地) | `OLLAMA_BASE_URL`（默认 `http://localhost:11434/v1`） |
| **Agnes-AI** | `AGNESAI_API_KEY` |
| **Exa** 搜索 | _无需_（默认） |
| **Tavily** 搜索 | `TAVILY_API_KEY` |
| **Brave** 搜索 | `BRAVE_API_KEY` |
| **Serper** 搜索 | `SERPER_API_KEY` |

</details>

<details>
<summary><b>配置文件与目录结构</b></summary>

配置从 `~/.pcb/`（用户级）与 `<项目>/.pcb/`（项目级）加载，项目级覆盖用户级。项目指令读取 `AGENTS.md`、`CLAUDE.md`、`.claude/CLAUDE.md`（文件存在则全部加载；`SAN.md` 不再使用）。

用户级（`~/.pcb/`）：

```
providers.json    # 提供商连接信息与当前模型
settings.json     # 权限、hooks、env、当前 persona
skills.json       # 技能状态
personas/         # persona 包：系统 prompt 片段、技能、设置
skills/           # 自定义技能定义
agents/           # agent 定义
commands/         # 自定义 slash 命令
plugins/          # 已安装插件
projects/         # 会话记录与索引
```

项目级（`.pcb/`）：

```
settings.json       # 权限、hooks、禁用工具
mcp.json            # MCP server 定义（团队共享）
mcp.local.json      # MCP server 定义（个人，git-ignored）
personas/           # 项目级 persona 包（覆盖用户级）
agents/*.md         # Subagent 定义
skills/*/SKILL.md   # 技能
commands/*.md       # Slash 命令
plugins/            # 项目级插件
plugins-local/      # 本地插件（git-ignored）
```

</details>

## 基准测试：Packboy Builder vs Claude Code

在 Apple Silicon 上对比 [Claude Code](https://claude.ai/code) v2.1.112，使用相同模型（`claude-sonnet-4-6`）：

| 指标 | Packboy Builder | Claude Code | 优势 |
|--------|---------|-------------|-----------|
| 下载大小 | 12 MB | 63 MB（+ Node.js 112 MB） | **小 5 倍** |
| 磁盘占用 | 38 MB | 175 MB | **小 4.6 倍** |
| 启动耗时 | ~0.01s | ~0.20s | **快 20 倍** |
| 启动内存 | ~32 MB | ~189 MB | **省 5.8 倍** |
| 简单任务 | ~2.4s / 39 MB | ~10.4s / 286 MB | **快 4.3 倍、省内存 7.3 倍** |
| 工具调用任务 | ~3.3s / 39 MB | ~26.0s / 285 MB | **快 7.9 倍、省内存 7.2 倍** |
| 框架上下文开销* | ~2.3k token | ~20.9k token | **省约 9 倍** |

<sub>*上下文开销 = 空回合下的 system prompt + 工具 schema，单独在 Packboy Builder v1.22.0 与 Claude Code v2.1.220 上测量，[方法见此](docs/operations/benchmark.md#7-context-overhead-first-turn)；其余各行来自 v1.13.2 / v2.1.112 那次测试。</sub>

特性大体可比 —— 差距来自客户端开销，不是能力缺斤少两。[`docs/operations/benchmark.md`](docs/operations/benchmark.md)

## 文档

- [文档索引](docs/index.md) —— 架构、特性、运维、参考资料的入口
- [架构](docs/concepts/architecture.md) —— 架构入口与阅读顺序
- [包结构图](docs/reference/package-map.md) —— 包归属与依赖边界
- [人设 Persona](docs/concepts/persona.md) —— 打包的系统 prompt、技能、agent 与设置
- [系统 Prompt](docs/concepts/harness-channels.md) —— Slot 模型、persona、技能/agent 注入
- [Subagents](docs/packages/2-feature/subagent.md) · [Skills](docs/packages/2-feature/skill.md) · [Plugins](docs/packages/2-feature/plugin.md) · [MCP](docs/packages/2-feature/mcp.md)
- [Hooks](docs/packages/2-feature/hook.md) · [Permissions](docs/concepts/permission-model.md) · [Tasks](docs/packages/2-feature/task.md)
- [Inspector](docs/packages/2-feature/inspector.md) —— 本地 Web UI，用于转录回放与调试
- 每个包的设计文档见 [`docs/packages/`](docs/packages/)，从[包索引](docs/packages/index.md)开始
