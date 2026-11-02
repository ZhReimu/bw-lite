# bw-lite

bw-lite 是一个轻量级 Vaultwarden SSH Agent 桌面应用。它只关注一件事：登录兼容 Vaultwarden API 和 Bitwarden 数据格式的密码库，读取其中的
SSH Key 条目，并把这些密钥暴露给本机 OpenSSH 使用。

项目使用 Wails v3 + Go + Vue 3 构建，后端负责登录、解密、SSH Agent 协议和系统托盘，前端负责登录、解锁、密钥列表和签名确认界面。

## 当前能力

- 登录 Vaultwarden 或暴露同样 API 路径的兼容服务端，支持自定义服务器地址。
- 只保存服务器地址、邮箱和可选的 2FA 记住令牌；不会把主密码、access token 或解密密钥写入磁盘。
- 支持二步验证验证码流程：TOTP、邮箱验证码、YubiKey OTP。
- 同步 Vault 中 `type=5` 的 SSH Key 条目，并解密名称、公钥、私钥和指纹。
- 实现标准 SSH Agent 协议，可被 `ssh`、`ssh-add`、`git` 等 OpenSSH 工具使用。
- 每次签名默认弹出 GUI 确认；可启用“记住授权”，在锁定前自动允许已确认过的密钥。
- 支持 SSHSIG 识别，能在 Git SSH 签名场景展示签名类型和 namespace。
- 支持锁定和解锁：锁定后清空内存中的私钥、access token、对称密钥和已记住授权。
- 提供系统托盘菜单：打开主界面、锁定/解锁、轻量模式、退出。
- 提供轻量模式：关闭 WebView 窗口释放前端资源，SSH Agent 继续在后台运行。
- 单实例运行：Windows 使用命名 Mutex，Linux/macOS 使用 `flock` 锁文件。
- 支持 PBKDF2-SHA256、Argon2id、AES-256-CBC、AES-256-CBC + HMAC-SHA-256。
- 兼容新版 HKDF-Expand 和旧版 HMAC-SHA-256 的 Bitwarden 密钥扩展方式。

暂不支持 Duo、U2F、WebAuthn、组织 Duo 这类需要外部交互的二步验证方式。Agent 也不支持通过 `ssh-add` 添加或删除密钥，密钥应在
Vaultwarden/Bitwarden 中管理。

## 已知限制

- **同一服务端配置多个部署密钥时无法保证选中正确的密钥**：当 Vault 中存在多个针对同一 SSH 服务端（例如 `gitea.com`）但分别授权不同仓库的部署密钥时，OpenSSH 客户端会按 `ssh-agent` 返回的顺序逐个尝试，且服务端认证通过、仓库权限校验失败时不会自动重试下一个 key。该限制源于 SSH Agent 协议本身——agent 只能按客户端传入的公钥签名，无法在 `Sign` 阶段判断密钥是否会通过目标仓库的权限校验。**推荐做法**：在 `~/.ssh/config` 中为不同仓库配置不同的 Host 别名（指向同一 `HostName`），让每个别名仅关联一个密钥，从而避免随机命中错误密钥。
- **不支持 Windows OpenSSH 之外的 SSH 客户端**：Windows 下默认监听 `\\.\pipe\openssh-ssh-agent`，使用 PuTTY/Pageant 等其他 SSH 客户端时需要额外的桥接工具。
- **不支持 `ssh-add` 增删密钥**：所有密钥均从 Vaultwarden 同步，agent 端的 `Add` / `Remove` / `RemoveAll` 调用会直接返回错误。

## 技术栈

- 后端：Go、Wails v3.0.0
- 前端：Vue 3、Vite、TypeScript
- SSH Agent：`golang.org/x/crypto/ssh/agent`
- Windows Named Pipe：`github.com/Microsoft/go-winio`
- 加密：PBKDF2、Argon2id、HKDF、AES-CBC、HMAC-SHA-256

## 环境要求

- Go：仓库当前声明 `go 1.26`
- Node.js 和 npm：前端默认使用 npm 安装和构建
- Task：用于执行 `Taskfile.yml`
- Wails v3 CLI：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
```

本机没有 Docker 时，直接跳过所有 Docker 相关任务。当前仓库的 `build:all`、非本机平台交叉编译、Linux/macOS 的部分打包任务可能会走
Docker 或依赖对应平台工具，建议优先在目标平台本机构建。

## 开发命令

```bash
# 启动 Wails 开发模式，默认 Vite 端口为 9245
task dev

# 构建当前平台
task build

# 运行已构建产物
task run

# 下载并整理 Go 依赖
task deps

# 运行 Go 测试
task test

# 格式化和静态检查
task fmt
task vet
task lint
```

前端依赖安装由构建任务自动处理，默认使用 npm。也可以通过变量切换：

```bash
PACKAGE_MANAGER=bun task build
```

## 构建产物

当前平台构建输出到 `build/bin/`：

- Windows：`build/bin/bw-lite.exe`
- Linux/macOS：`build/bin/bw-lite`

Windows 打包任务支持 NSIS 和 MSIX：

```bash
task package
task windows:package FORMAT=msix
```

Linux 打包任务包含 AppImage、deb、rpm、Arch 包；macOS 打包任务生成 `.app` bundle。这些任务需要对应系统工具链，跨平台路径可能依赖
Docker，本仓库环境中可按需跳过。

## 使用方式

启动应用：

```bash
# Windows
.\build\bin\bw-lite.exe

# Linux / macOS
./build/bin/bw-lite
```

开启详细日志：

```bash
.\build\bin\bw-lite.exe -v
./build/bin/bw-lite --verbose
```

首次登录需要输入服务器地址、邮箱和主密码。登录成功后，应用会自动加载 SSH Key 并启动本机 SSH Agent。

下次启动时，登录页会自动填充已保存的服务器地址和邮箱，只需要重新输入主密码。数据目录位于可执行文件同级的 `data`：

```text
./data/vault-cache.json
```

`vault-cache.json` 统一保存登录服务器、邮箱、可选 2FA 记住令牌、“记住授权”设置，以及用于离线解锁的个人 SSH Key 密文、KDF 参数和主密钥加密的用户密钥。它不包含主密码、access token、refresh token、解密后的用户密钥或私钥明文。缓存格式不兼容旧版本，版本不匹配或内容损坏时应用会直接报告读取错误。

使用默认构建产物时，实际数据目录为 `build/bin/data`。

Windows 的 WebView2 浏览器数据也保存在此目录。旧版默认目录中的浏览器数据不会自动迁移。

在线登录及手动刷新成功后会原子更新缓存。除二步验证 challenge 外，远端登录失败时会自动尝试使用同账号的最近一次缓存；缓存仍必须通过当前输入的主密码解锁，密码错误时不会进入主界面。离线状态会在主界面显示最近同步时间，服务器恢复后可点击刷新并重新输入主密码恢复在线同步。

### 从 Edge Bitwarden 缓存导入

当前只读导入器严格支持 Bitwarden Edge 扩展 `2026.7.0`。关闭 Edge 后准备以下目录：

```text
./data/edge-bitwarden-cache/
├── manifest.json
└── leveldb/
    ├── CURRENT
    ├── MANIFEST-*
    ├── *.ldb
    └── *.log
```

Windows 默认配置文件中的源路径：

```text
%LOCALAPPDATA%\Microsoft\Edge\User Data\Default\Local Extension Settings\nngceckbapebfimnlniiiahkandclblb
%LOCALAPPDATA%\Microsoft\Edge\User Data\Default\Extensions\nngceckbapebfimnlniiiahkandclblb\2026.7.0_0\manifest.json
```

将第一个目录完整复制为 `leveldb`，并复制第二个文件到快照根目录。登录页填写同一账号的服务器、邮箱和登录主密码后点击“使用主密码从 Edge 缓存导入”。这里必须使用登录 Bitwarden/Vaultwarden 时的主密码，不能使用 Edge PIN、Windows Hello、验证码或系统密码。导入过程以只读模式打开快照，只导入个人 SSH Key；组织 SSH Key 会跳过。已有同账号缓存时，仅接受同步时间更新的 Edge 快照。

## SSH Agent 配置

默认监听地址：

- Windows：`\\.\pipe\openssh-ssh-agent`
- Linux/macOS：`~/.bw-lite-ssh-agent.sock`

如果需要自定义 socket 路径，可以在启动前设置 `BW_SSH_AUTH_SOCK`：

```bash
export BW_SSH_AUTH_SOCK="$HOME/.custom-bw-lite.sock"
./build/bin/bw-lite
```

Linux/macOS 需要让 OpenSSH 使用该 socket：

```bash
export SSH_AUTH_SOCK="$HOME/.bw-lite-ssh-agent.sock"
ssh-add -l
ssh -T git@github.com
```

主界面里的“Socket 路径”按钮会复制对应的 `export SSH_AUTH_SOCK=...` 命令。

Windows 默认监听 OpenSSH 常用 Named Pipe，通常不需要额外设置：

```powershell
ssh-add -l
ssh -T git@github.com
```

如果系统里已有其他程序占用了 `\\.\pipe\openssh-ssh-agent`，bw-lite 会启动失败或无法接管该 Agent 地址，需要先关闭冲突的
Agent。

## 主要交互

登录页：

- 输入服务器地址、邮箱、主密码。
- 如果服务端要求二步验证，会进入验证码输入流程。
- 邮箱验证码会调用 `/api/two-factor/send-email-login` 发送验证码。
- “记住此设备”会保存服务端返回的 2FA 记住令牌。
- 已保存登录配置时，登出按钮会清除本地保存的登录配置。

主界面：

- 查看运行状态、加载的 SSH Key 数量和 socket 路径。
- 查看 SSH Key 列表。
- SSH Key 在界面和 Agent 中统一按“收藏优先、名称、指纹”稳定排序。
- 点击或右键密钥可以复制公钥、指纹或私钥。
- 锁定状态下输入主密码重新登录并加载密钥。

签名确认：

- 每次 SSH 签名会弹出确认对话框。
- 对话框显示密钥名称、指纹、签名类型；Git SSH 签名会尽量显示 namespace。
- 开启“记住授权”后，同一会话内已允许过的密钥会自动通过。
- 锁定密码库会清空所有已记住授权。

菜单和托盘：

- 文件菜单：锁定密码库、记住授权、刷新密钥列表、登出、退出。
- 系统托盘：打开主界面、锁定/解锁密码库、轻量模式、退出。
- 关闭主窗口不会退出应用，只会隐藏到托盘。
- 轻量模式会关闭主窗口释放 WebView 资源，重新打开主界面时再创建窗口。

## Git SSH 签名示例

```bash
export SSH_AUTH_SOCK="$HOME/.bw-lite-ssh-agent.sock"
ssh-add -l

git config --global gpg.format ssh
git config --global user.signingkey "ssh-ed25519 AAAA..."
git commit -S --allow-empty -m "test ssh signing"
```

Windows 通常可以省略 `SSH_AUTH_SOCK` 设置，但仍需要确认 Git/OpenSSH 使用的是 Windows OpenSSH。

## 项目结构

```text
bw-lite/
├── main.go                         # Wails 应用入口、命令行参数、单实例锁
├── internal/
│   ├── app/                        # Wails 后端服务、菜单、托盘、窗口生命周期
│   ├── crypto/                     # Bitwarden EncString 解密和密钥派生
│   ├── logger/                     # 日志等级
│   ├── sshagent/                   # SSH Agent 协议、socket/named pipe、签名确认
│   ├── vault/                      # Vaultwarden API 客户端
│   └── vaultcache/                 # 账号设置与加密密码库缓存
├── frontend/
│   ├── src/                        # Vue 登录页、主界面和全局样式
│   ├── bindings/                   # Wails 生成的前端绑定
│   └── package.json                # 前端依赖和脚本
├── build/                          # Wails 构建资源、图标、平台打包任务
│   └── bin/                        # 构建输出目录
├── scripts/                        # 辅助脚本（图标生成等）
├── Taskfile.yml                    # 顶层任务入口
├── wails.json                      # Wails 项目信息
└── go.mod                          # Go 模块定义
```

## 安全边界

- 主密码不会保存到磁盘。
- 登录成功后只持有内存中的 access token 和解密密钥。
- 锁定密码库会清空内存中的私钥文本、签名器、access token、对称密钥和自动授权记录。
- `vault-cache.json` 使用 `0600` 权限写入，其中可能包含 2FA 记住令牌，仍应按敏感文件处理。
- `-v`/`--verbose` 会输出详细的请求、密钥派生参数和解密过程信息，但不会输出主密钥、用户密钥或主密码哈希。

## License

MIT
