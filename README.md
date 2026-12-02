<h1 align="center">
  <img src="docs/ai-quota-logo.svg" alt="" width="40" height="40" align="middle">
  AIQuota
</h1>

AIQuota 是一款轻量的 GNOME 顶栏监控工具，用于查看 AI 服务的用量、额度、点数和重置时间。

AIQuota 面向使用 GNOME Shell 的 Linux 桌面，由原生 GJS 扩展和一个轻量的 Go 后台服务组成。

> **项目状态**　目前支持监控 ChatGPT/Codex 和 Google Antigravity。Codex 额度来自本地 app-server，Antigravity 额度可通过官方 CLI 的状态栏 JSON 钩子获取。

## 产品目标

- 在 GNOME 顶栏显示 AIQuota 图标，点击即可打开紧凑的原生菜单。
- 展示已启用的 AI 服务、各额度周期、剩余额度和重置时间。
- 保持界面紧凑清晰，适配 GNOME 浅色和深色主题。
- 用 Go 实现服务适配、轮询和用量数据标准化，用 GJS 实现 GNOME Shell 界面。
- 以 Ubuntu 和 Debian 软件包作为主要安装方式。

## 设计参考

弹出菜单的视觉设计参考了 [AI Usage Bar](https://github.com/wilfison/ai-usagebar)，包括紧凑的服务分区、清晰的横向进度条、克制的状态色和醒目的重置时间。AIQuota 的界面和代码独立实现。

## 技术架构

| 层级 | 技术 | 职责 |
| --- | --- | --- |
| GNOME 集成 | GJS | 顶栏图标、弹出菜单、首选项和 GNOME 通知 |
| 用量服务 | Go | 服务适配、认证集成、轮询、数据标准化和缓存 |
| 本地进程间通信 | D-Bus 会话总线 | 在 GJS 扩展和 Go 服务之间传递数据 |
| 用户服务 | systemd --user | 在已登录的用户会话中运行 Go 服务 |
| 凭据管理 | Secret Service / GNOME Keyring | 存储用户提供的 API 凭据 |
| 打包 | Debian 软件包 | 安装 Go 服务、GNOME 扩展和用户服务单元 |

各服务的用量和状态独立显示。

## 项目文档

- [实施计划](docs/EXECUTION_PLAN.md)涵盖架构、服务接入策略、数据模型、安全、打包、里程碑和验收标准。
- [界面规范](docs/UI_SPEC.md)说明顶栏行为、弹出菜单布局、视觉规则和交互要求。
- [D-Bus 接口](docs/DBUS.md)和[快照结构](docs/snapshot.schema.json)定义后台服务与界面之间的数据接口。

## Debian 软件包

在已安装 Go 和 dpkg 的 amd64 或 arm64 Debian/Ubuntu 系统上构建并安装。

```bash
./scripts/build-deb.sh
sudo apt install "./dist/ai-quota_0.1.2_$(dpkg --print-architecture).deb"
```

软件包需要 GNOME Shell 50。安装后，在应用启动器中搜索并打开 **AIQuota**，即可启动后台服务并启用顶栏图标。如果 GNOME 尚未识别新安装的扩展，请注销并重新登录后再打开 AIQuota。顶栏菜单提供 **刷新** 和 **退出** 两个按钮。点击 **退出** 会停止后台服务并隐藏图标。再次打开 AIQuota 即可恢复监控。

Codex/GPT 使用已登录的本地 Codex app-server。AIQuota 大约每五分钟在后台通过已登录的 `agy` CLI 查询 Antigravity 额度，并从服务的 `PATH` 和 `~/.local/bin` 中查找 `agy`。查询失败时会保留最近一次可用的数据，并在下次服务刷新时重试。超过 10 分钟的数据会标记为已过期。

已有的 Antigravity 状态栏钩子仍可通过本地缓存提供数据。

### 从旧版用户级安装迁移

旧版安装脚本将用户服务单元、扩展和启动命令放在优先于 Debian 软件包的路径中。请在桌面会话中停用这些组件并将文件移至备份目录。旧版 Antigravity 状态栏钩子可以继续写入同一缓存，也可以将命令切换为软件包提供的 `/usr/libexec/ai-quota/antigravity-statusline`。

```bash
gnome-extensions disable ai-quota@aiquota
systemctl --user disable --now ai-quota.service
backup=$(mktemp -d "$HOME/ai-quota-legacy.XXXXXX")
mv "$HOME/.local/bin/ai-quota" "$HOME/.config/systemd/user/ai-quota.service" \
   "$HOME/.local/share/gnome-shell/extensions/ai-quota@aiquota" "$backup/"
systemctl --user daemon-reload
```

安装软件包后，注销并重新登录，让 GNOME 加载系统安装的扩展，然后从应用启动器打开 AIQuota。

### 卸载

在 AIQuota 中点击 **退出**，停止当前桌面会话的服务。如果 Antigravity CLI 的状态栏命令指向软件包提供的脚本，请先移除或替换该设置。

```bash
sudo apt remove ai-quota
```

依赖已安装时，也可以用 `sudo dpkg -i ./path/to/ai-quota.deb` 安装，用 `sudo dpkg -r ai-quota` 卸载。

## 许可证

本项目采用 MIT 许可证。各服务的名称和商标归其各自所有者所有。AIQuota 是独立项目，与上述 AI 服务提供商无隶属关系。
