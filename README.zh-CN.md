<div align="center">

<img src="docs/assets/logo.png" width="112" alt="SkillDeck 图标" />

# SkillDeck

**一个技能库，管好所有 AI Agent 的技能。**
找出散落在 Claude Code、Cursor、Codex、Gemini CLI、OpenCode 和 GitHub Copilot 里的技能，<br />
每个技能只保留一份，再链接给需要它的每个 Agent。

[![CI](https://github.com/amemiya02/SkillDeck/actions/workflows/ci.yml/badge.svg)](https://github.com/amemiya02/SkillDeck/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/amemiya02/SkillDeck?include_prereleases&sort=semver&label=release)](https://github.com/amemiya02/SkillDeck/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/amemiya02/SkillDeck?logo=go&logoColor=white)](go.mod)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-4f5fd6)](#安装)
[![MCP](https://img.shields.io/badge/MCP-server%20included-23885a)](#在-agent-里使用mcp)

[English](README.md) · 简体中文

<img src="docs/assets/screenshot-zh.png" alt="SkillDeck 桌面应用：技能库，每个 Agent 的链接用一格颜色表示" />

</div>

## 为什么需要 SkillDeck

每个编程 Agent 都有自己的技能目录。同一个技能装进三个 Agent，就会有三份副本，慢慢变得不一样，还会多出一堆谁也记不清从哪来的重复副本。

SkillDeck 只守一条规则：**每个技能只在 `~/.skilldeck/store/` 存一份，Agent 拿到的是指向它的链接。**

- **全部找出来**：一次扫描覆盖所有支持的 Agent 的全局技能目录、已登记的工作区，以及你额外添加的路径。
- **合并重复副本**：和技能库版本完全一样的副本，一键换成链接；内容不同的副本会单独列出，由你决定保留哪个版本。被替换的副本都会移到 `~/.skilldeck/backups/`，不会被删除。
- **随处链接**：给某个 Agent 打开一个技能，SkillDeck 会创建符号链接（Windows 上用无需管理员权限的 NTFS 目录联接；不能建链接时，用带哈希校验的复制）。
- **保持健康**：体检会找出断开的链接、内容漂移的副本、重名和无效的 `SKILL.md` frontmatter，能自动修的就安全修复。
- **不丢数据**：不是 SkillDeck 管理的东西，链接器绝不覆盖或删除；收录中途失败会自动回滚。

## 功能

| | |
| --- | --- |
| 🗂 **技能库** | 列出所有已管理的技能，每行一条彩色条，显示它链接到了哪些 Agent。点一格即可链接或取消链接。 |
| 🔎 **散落** | 按 Agent 分组显示未管理的技能，可以**收录**、**原地跟踪**（适合提交在 Git 里的项目技能），或合并重复副本。 |
| 🩺 **体检** | 健康检查，一键安全修复。CLI 和 MCP 服务用的是同一套引擎。 |
| ⬇️ **安装** | 从 GitHub 仓库、子目录链接或本地文件夹安装，并链接到你选的 Agent。 |
| 🧩 **工作区** | 把技能链接到单个项目的 `.claude/skills`、`.cursor/skills` 等目录，而不是全局目录。 |
| 🔄 **更新** | 桌面应用会检查 GitHub Releases，校验 SHA-256 后安装新版本并重启。 |
| 🌐 **多语言** | 支持简体中文和英文，跟随系统语言，也可以在设置里切换。 |
| ⌨️ **键盘优先** | `⌘K` 快速跳转，`/` 筛选，`j`/`k` 上下移动，`⌘I` 安装，`⌘N` 新建技能。 |

<table>
  <tr>
    <td><img src="docs/assets/screenshot-light.png" alt="浅色模式下的技能库" /></td>
    <td><img src="docs/assets/screenshot-doctor.png" alt="体检：合并重复副本" /></td>
  </tr>
</table>

## 安装

### 直接下载

每个 [GitHub Release](https://github.com/amemiya02/SkillDeck/releases) 都附带 macOS（Apple 芯片和 Intel）、Windows、Linux 的预编译版本：

- `SkillDeck_<版本>_macOS_<arm64|x64>.dmg`：打开后把 SkillDeck 拖进「应用程序」。应用暂未公证，第一次打开时请到「系统设置 → 隐私与安全性」点**仍要打开**。
- `skilldeck-desktop_<版本>_<系统>_<架构>`：桌面应用的单个可执行文件（Windows、Linux、macOS），可以自动更新。
- `skilldeck_<版本>_<系统>_<架构>`：`sd` 命令行和 MCP 服务，单个静态二进制文件。

### 从源码构建

需要 Go 1.26+、Node 22+ 和 pnpm 10+。

```bash
git clone https://github.com/amemiya02/SkillDeck.git && cd SkillDeck

CGO_ENABLED=0 go build -o bin/sd ./cmd/sd          # 命令行 + MCP 服务（不依赖 CGO）
(cd frontend && pnpm install && pnpm build)         # 桌面应用会内嵌 frontend/dist
go build -o bin/skilldeck-desktop ./cmd/desktop

./bin/skilldeck-desktop                             # 原生窗口
./bin/skilldeck-desktop --web                       # 或浏览器模式：http://127.0.0.1:47321
```

在 Linux 上构建桌面应用，还需要安装 `libgtk-4-dev`、`libwebkitgtk-6.0-dev` 和 `libsoup-3.0-dev`。

## 快速上手

1. **打开 SkillDeck → 散落**，点**收录全部安全项**：新技能移进技能库并在原处留下链接，完全一样的重复副本直接换成链接。
2. **体检**，点**自动修复安全问题**：对和技能库内容不同的副本，选**使用技能库版本**（原副本会备份），或者用新 ID 收录它。
3. **技能库**：点彩色格子，决定哪个 Agent 用哪个技能。

在终端里也是同样的流程：

```bash
sd scan                          # 列出未管理的技能
sd adopt --all                   # 收录新技能，合并完全一样的重复副本
sd merge ~/.codex/skills/pdf     # 把一个重复副本换成链接（内容不同时加 --force）
sd link pdf -t cursor            # 把技能链接到另一个 Agent
sd doctor --fix                  # 体检并安全修复
sd add https://github.com/owner/repo/tree/main/skills/my-skill -t claude-code
```

所有命令都支持 `--json`、`--yes` 和 `--home <目录>`。退出码保持稳定，方便 Agent 在脚本里使用：

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 运行时错误 |
| `2` | 用法错误 |
| `3` | 找不到技能 |
| `4` | 安全冲突（目标位置已有未管理的内容） |
| `5` | `sd doctor` 发现错误 |

## 在 Agent 里使用（MCP）

`sd mcp` 通过 stdio 提供 10 个有类型的工具：`list_skills`、`search_skills`、`inspect_skill`、`enable_skill`、`disable_skill`、`install_skill`、`adopt_skill`、`validate_skill`、`scaffold_skill`、`run_doctor`。运行 `sd init` 会安装内置的 `skill-manager` 技能，教你的 Agent 使用这些工具。

<details>
<summary>Claude Code · Cursor · 通用 MCP JSON</summary>

```json
{ "mcpServers": { "skilldeck": { "command": "sd", "args": ["mcp"] } } }
```
</details>

<details>
<summary>Codex（<code>~/.codex/config.toml</code>）</summary>

```toml
[mcp_servers.skilldeck]
command = "sd"
args = ["mcp"]
```
</details>

<details>
<summary>OpenCode（<code>opencode.json</code>）</summary>

```json
{ "mcp": { "skilldeck": { "type": "local", "command": ["sd", "mcp"], "enabled": true } } }
```
</details>

## 工作原理

```text
            ~/.skilldeck/store/<技能>/            唯一一份
                        │
        ┌──────────┬────┴─────┬──────────┬──────────┐
        ▼          ▼          ▼          ▼          ▼
   ~/.claude/  ~/.cursor/  ~/.codex/  ~/.gemini/  ~/.agents/     符号链接 · 目录联接 · 复制
    skills/     skills/     skills/    skills/     skills/
```

状态保存在 `~/.skilldeck/manifest.toml`（可用 `SKILLDECK_HOME` 修改位置）。`internal/core` 里的引擎由命令行（`cmd/sd`）、MCP 服务（`internal/mcp`）和 Wails v3 桌面应用（`cmd/desktop`）共用。桌面应用会监听 manifest，在终端或 Agent 里做的修改会立即显示出来。manifest 结构和安全规则见 [docs/architecture.md](docs/architecture.md)。

## 开发

```bash
go test -race ./...                                          # 全部 Go 测试
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...         # 检查 Windows 目录联接代码
(cd frontend && pnpm build)                                  # 类型检查 + 打包
wails3 generate bindings -ts -d frontend/bindings ./cmd/desktop   # 修改 SkillService 后重新生成
```

开发前端时，先运行 `./bin/skilldeck-desktop --web`，再在 `frontend/` 里运行 `pnpm dev`，Vite 会把 `/api` 代理到 Go 服务。

**发布**：推送 `vX.Y.Z` 标签。[发布工作流](.github/workflows/release.yml)会用 GoReleaser 构建命令行，在各平台构建桌面应用，上传校验和，然后发布 Release。应用内更新读取的就是这个 Release。

## 参与贡献

欢迎提 Issue 和 Pull Request。提 PR 前请运行[开发](#开发)里的命令。修改链接器或存储时，必须遵守 [CLAUDE.md](CLAUDE.md#architecture) 里的安全规则：绝不覆盖或删除未管理的路径，失败时回滚。

Agent 图标来自 [Simple Icons](https://simpleicons.org)（CC0），Codex 图标为原创绘制。
