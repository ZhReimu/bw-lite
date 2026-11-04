# 构建资源

使用根目录 `Taskfile.yml` 构建，打包配置在 `viva.toml`。

- `appicon.svg`：图标源文件，运行 `task icons` 生成平台图标。
- `appicon.png`：打包图标。
- `windows/icon.ico`：Windows 可执行文件图标，保留全部尺寸。
- `windows/info.json`：公司、产品、描述、版权、原始文件名等元数据。版本由构建时的 Git 版本覆盖。
- `darwin/icons.icns`：macOS 图标资源。
- `bin/`：构建产物及运行后的 `data/`，不提交仓库。

`task build` 构建原生程序；Windows 额外运行 `scripts/windows-resources` 嵌入资源，校验 GUI 子系统和资源节。`task package` 打包已有构建产物。

运行数据与日志位于可执行文件同级 `data/`：`vault-cache.json`、`edge-bitwarden-cache/`、`bw-lite.log`。
