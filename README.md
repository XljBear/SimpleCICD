# EasyCICD

一个可独立部署的轻量级 CI/CD 系统：Go 后端 + Vue 3 / TypeScript 前端 + SQLite。前端构建产物通过 `go:embed` 内嵌到后端可执行文件中，最终只需要一个二进制文件和一份数据目录即可运行。

## 功能特性

- 用户与权限
  - 系统角色：`admin` / `developer`
  - 项目权限：仅可见、可构建、项目管理
  - 账号设置：所有用户可修改自己的账号名和密码；管理员可在用户管理中编辑其他用户
  - JWT 登录鉴权，密码使用 bcrypt 存储

- 项目管理
  - Git 仓库地址、监听分支、Webhook Secret
  - 项目启用/停用
  - 镜像名称配置，默认使用项目名
  - 项目成员授权
  - 最近构建状态、耗时、镜像 Tag 概览

- SSH 密钥与服务器
  - 支持生成/导入 SSH 私钥并统一管理
  - 服务器支持私钥或账号密码登录
  - 一台服务器可关联多个项目
  - 服务器仅保存连接信息，部署目录、部署方式、端口映射等配置放在项目中

- 图形化流水线
  - 基于 Vue Flow
  - 每个项目一条流水线，创建项目时自动生成，无需手动创建
  - 固定起始节点「拉取源码」
  - 支持脚本、Docker 构建、部署节点、自定义网络请求、远程 Shell、推送镜像到仓库、构建目录打包 ZIP、传输文件/文件夹到服务器
  - 支持拖动排序、节点编辑、删除步骤
  - 部署节点可选择目标服务器，不选则部署到项目下所有启用服务器
  - 某一步失败后流水线立即中断，后续步骤标记为跳过

- 构建与日志
  - 支持手动触发和 Webhook 触发
  - 构建编号按项目独立从 1 开始
  - 同一项目再次触发构建时，会自动取消该项目仍在进行中的旧构建
  - 分支匹配、commit 去重
  - Webhook 支持 GitHub 签名、GitLab Token、Gitee Token、通用 Token 或请求体 secret
  - 实时查看步骤状态、输出日志、单步耗时和构建总耗时
  - 拉取源码、Docker 构建/推送、远程部署等长耗时命令按行实时写入日志，不再等命令结束才整块输出
  - 支持取消正在运行/排队的构建
  - 脚本步骤跨平台执行：Linux/macOS 使用 `bash`，Windows 默认使用 `cmd.exe`

- 镜像与部署
  - Docker 构建后自动打版本 Tag
  - 镜像传输支持两种方式：本地 `docker save | SSH stdin | docker load`，或通过镜像仓库（先 push，远端再 `docker pull`）
  - 可管理多个 Docker Registry，保存时密码加密存储，配置页可测试连接
  - 项目「本地镜像」页可查看构建机上该项目的残留镜像，并按保留数清理旧构建版本（不碰 `latest` 与其他项目镜像）
  - BuildKit 权限异常时自动回退 legacy builder
  - 支持 `docker run` 和 `docker compose` 两种部署方式
  - 通过 `.env` 写入 `APP_IMAGE` 和 `IMAGE_TAG`
  - 支持多个端口映射，也支持不映射端口
  - 每台服务器自动保留最近 N 个镜像版本（数量可在系统设置中配置，默认 7）
  - 支持历史版本回滚

- 系统维护
  - 构建工作区统计
  - Docker 磁盘占用统计（镜像、容器、构建缓存、数据卷的总占用与可回收空间，需本机 Docker daemon 运行）
  - 按保留次数清理历史工作区
  - 一键清空所有历史工作区
  - 正在运行或排队中的构建工作区受保护

## 技术栈

- 后端：Go、SQLite（`modernc.org/sqlite`，纯 Go 驱动）
- 前端：Vue 3、TypeScript、Vite、Element Plus、Pinia、Vue Router、Vue Flow
- 部署：单文件 Go 二进制，前端静态资源通过 `go:embed` 内嵌

## 目录结构

```text
.
├── main.go                 # 后端入口
├── go.mod / go.sum         # Go 依赖
├── internal/               # 后端业务代码
│   ├── api/                # HTTP 接口与静态资源服务
│   ├── auth/               # JWT 与权限中间件
│   ├── core/               # 流水线、Git、Docker、部署、清理
│   ├── model/              # 数据模型
│   ├── store/              # SQLite 存储层
│   └── util/               # 通用工具
├── frontend/               # 前端源码
├── web/
│   └── dist/               # 前端编译产物，需保留，供 go:embed 使用
├── data/                   # 运行时数据，默认不提交到 git
│   ├── cicd.db             # SQLite 数据库
│   ├── keys/               # SSH 密钥
│   └── workspaces/         # 构建工作区
├── Makefile                # 构建 / 运行 / 测试
└── .gitignore
```

## 快速开始

### 1. 构建

`make`（或 `make all`）会先编译前端到 `web/dist/`，再一次性构建三个平台的可执行程序，输出到 `dist/`：

```bash
make
```

产物（默认 AMD64 架构）：

```text
dist/easycicd-linux-amd64
dist/easycicd-darwin-amd64
dist/easycicd-windows-amd64.exe
```

构建采用最小体积配置：`CGO_ENABLED=0` 静态链接、`-trimpath` 去除本地路径、`-ldflags="-s -w"` 去除符号表与调试信息、`-buildvcs=false` 不嵌入 git 信息。

也可以只构建某个平台（会先确保前端已编译）：

```bash
make build-linux
make build-darwin
make build-windows
```

仅重新编译前端：

```bash
make frontend
```

`web/dist/` 不纳入 git，新克隆仓库后首次构建会自动生成。可用 `make clean` 清理 `dist/` 与 `web/dist/`。

### 2. 启动

本地直接编译运行（监听 `:18080`，数据目录 `./data`）：

```bash
make run
```

或使用构建好的二进制（以 linux 为例）：

```bash
./dist/easycicd-linux-amd64 -addr :18080 -data ./data
```

也可以自定义监听地址和数据目录：

```bash
./dist/easycicd-linux-amd64 -addr :18080 -data /path/to/data
```

默认管理员账号：

```text
admin / admin123
```

该账号密码仅在首次初始化数据库时生效，登录后请尽快修改或新建管理员。

## 命令行参数

```text
-addr          监听地址，默认 :8080；make run 默认使用 :18080
-data          数据目录，默认 ./data
-web           已废弃，前端已内嵌；保留仅为兼容旧启动命令
-admin-user    初始管理员用户名，默认 admin
-admin-pass    初始管理员密码，默认 admin123
```

## 环境变量

```text
CICD_SHELL    覆盖 script 步骤使用的 shell，可选 bash / cmd / powershell。
              不设置时按系统自动选择：Linux/macOS 用 bash，Windows 用 cmd.exe。
```

Windows 下会自动把常见 bash 写法转换为 `cmd.exe` 语法，例如 `export KEY=VALUE`、`mkdir -p`、`rm -rf`、`$VAR` / `${VAR}`。复杂 bash 脚本建议在非 Windows 机器执行，或设置 `CICD_SHELL=bash` 并确保系统已安装 Git Bash。

## 系统设置

管理员可在「系统维护」页面配置以下两项，保存后立即生效并持久化到 `data/cicd.db` 的 `settings` 表：

- **同时构建数量**：允许同时运行的构建数，默认 `1`，范围 `1` 到 `20`。调小上限不会影响正在运行的构建，排队的构建会等待空闲槽位。
- **镜像版本保留数量**：每台服务器保留的最近镜像版本数，默认 `7`，范围 `1` 到 `50`。每次部署新版本时，服务器按此数量截断 `.versions` 清单并清理超出的旧镜像。

## Webhook 配置

Webhook 地址格式：

```text
POST http://<host>:<port>/api/webhook/<项目ID>
```

在项目设置中配置 Webhook Secret。系统支持以下校验方式：

- GitHub：`X-Hub-Signature-256`
- GitLab：`X-Gitlab-Token`
- Gitee：`X-Gitee-Token`
- 通用：`X-CICD-Token`
- 通用 JSON：请求体中包含 `secret`

如果 Secret 疑似泄露，可在项目设置 → Webhook 配置中点击「重置」重新生成（需项目管理员权限）。重置后旧 Secret 立即失效，需同步更新 Git 平台侧的 Webhook Secret 配置，否则 Webhook 将停止触发。

只有目标分支的 Push 事件才会触发构建；各平台的 Merge Request / Pull Request / Issue / Note / Tag Push 等非 Push 事件会被忽略。系统会统一校验请求头（`X-Gitee-Event` / `X-Gitlab-Event` / `X-GitHub-Event` / `X-Gitea-Event` / `X-Gogs-Event`）、请求体 `hook_name` 和 `object_kind`，任意一处明确表示非 Push 都不触发，避免合并请求事件重复触发。相同 commit 通过数据库唯一约束去重，并发重复请求也只会触发一次。停用的项目会忽略 Webhook。

## 失败流水线

流水线页面在主流程图下方提供一条独立的「失败流水线」：

- 主流水线任意步骤失败时，统一执行这条失败流水线
- 失败流水线执行成功后，本次构建仍标记为失败
- 失败流水线自身失败时，也会记录到构建日志
- 失败流水线支持所有步骤类型，可按需要排序
- 失败流水线步骤会作为独立步骤写入构建日志，便于区分主流程和失败处理流程

## 脚本步骤与构建变量

执行脚本、网络请求、远程 Shell 步骤都支持在内容中使用构建变量，执行前会替换为本次构建的实际值：

```text
${BUILD_ID} ${BUILD_NO} ${PROJECT_ID} ${PROJECT_NAME}
${BRANCH} ${COMMIT} ${IMAGE_TAG} ${TRIGGER} ${OPERATOR}
```

例如本地脚本步骤：

```bash
echo "构建 #${BUILD_NO}，分支 ${BRANCH}，提交 ${COMMIT}"
curl -X POST https://example.com/notify -d "project=${PROJECT_NAME}"
```

未识别的变量会保持原样，仍交给 shell 处理（如 `${HOME}`）。脚本的工作目录也支持这些变量。

镜像 tag 规则为 `<image_name>:b${BUILD_NO}-<commit>`，其中 `${BUILD_NO}` 是项目内构建编号，每个项目从 1 开始。历史 tag 保持原样，不会自动改名；规则从下一次构建开始生效。

### 项目自定义变量

每个项目可以有自己的自定义变量，在「项目 → 构建变量」页维护（仅项目管理员及以上可增删改，其他成员只读）：

- 变量名只允许大写字母、数字和下划线，且不能以数字开头（如 `API_TOKEN`、`NODE_2`）
- 不能与内置变量重名；同名时内置变量优先
- 在项目「流水线」页的「构建变量」弹窗中可查看全部内置变量与项目自定义变量
- 自定义变量同样可用于脚本、工作目录、网络请求、远程 Shell、Registry Push、打包 ZIP、文件传输步骤

例如配置变量 `API_TOKEN` 后，脚本中可直接引用：

```bash
curl -H "X-Token: ${API_TOKEN}" https://example.com/deploy
```

### 构建记录脱敏

构建日志与部署记录在**写入数据库前**即做脱敏，避免明文凭证落库（升级前的历史记录在读取时也会兜底脱敏）：

- Git 地址中的凭证：`https://user:token@host/repo` → `https://***@host/repo`
- URL 查询参数中的敏感键：`token` / `access_token` / `api_key` / `key` / `secret` / `password` / `auth` / `signature` 等，值替换为 `******`
- 部署日志不再显示服务器 IP / 端口 / 用户名，而是显示配置的服务器名称（如 `已连接到 testServer`）；历史日志中的裸 IP 仍会被兜底打码
- 项目自定义变量值：在日志中全部替换为 `******`（如脚本 `echo ${API_TOKEN}` 的输出）。采用全局替换以覆盖变量连续拼接的场景（如 `${A}${A}${A}`），因此若变量值本身很短（如 `123`），日志中其他相同数字串（如构建号 `b123`）也可能被一并打码——安全优先，请知悉。

## 网络请求步骤

流水线中可以添加「网络请求」步骤，用于通知外部系统、触发审批或调用任意 HTTP API。

- 支持 `GET` / `POST` / `PUT` / `PATCH` / `DELETE` / `HEAD`
- 可配置请求地址、请求头（每行 `Key: Value`）、请求体、超时（默认 30 秒，最大 300 秒）
- 可配置期望状态码；不配置时接受任意 `2xx`
- 响应状态码和响应体会写入构建日志，响应体最多记录 10000 字符
- 请求地址、请求头和请求体支持以下变量：
  ```text
  ${BUILD_ID} ${BUILD_NO} ${PROJECT_ID} ${PROJECT_NAME}
  ${BRANCH} ${COMMIT} ${IMAGE_TAG} ${TRIGGER} ${OPERATOR}
  ```

## 远程 Shell 步骤

流水线中可以添加「远程 Shell」步骤，通过项目已配置的部署服务器 SSH 信息，在远程机器执行 Shell 命令。

- 默认在项目的所有启用服务器执行，也可指定部分服务器
- 支持配置工作目录、Shell 指令和超时（默认 30 秒，最大 300 秒）
- 复用服务器配置的密钥或密码认证，不需要额外配置 SSH
- 支持与本地脚本步骤相同的构建变量
- 每台服务器的输出会写入构建日志；任意一台执行失败即中断流水线
- 构建取消或超时时会关闭 SSH 会话，中断远程命令

## 打包 ZIP 与文件传输步骤

流水线提供两个基于构建产物的步骤：

- **打包为 ZIP**：把构建目录下的指定文件夹打包成 zip。源路径与压缩包路径都必须是构建目录内的相对路径，禁止 `..` 越界和指向外部的符号链接；压缩包默认保存为 `<源文件夹名>.zip`，也可以自定义路径，但必须仍在构建目录内，从而随工作区自动清理。
- 填写远程解压目录并指定服务器后，会把 zip 通过 SSH 上传到服务器并用 `unzip` 解压到目标目录；远程解压目录留空则只在本地打包。
- **传输文件到服务器**：把构建目录下的文件或文件夹通过 SSH 流式传输到远程目标目录。文件按原名放置，文件夹以同名子目录放置；无需在服务器安装 `scp`。
- 两个步骤都复用项目的部署服务器 SSH 配置，未指定服务器时对全部启用服务器执行，支持构建变量和超时设置（默认 30 秒，最大 300 秒）。

## 镜像仓库与推送步骤

左侧「镜像仓库」菜单可管理多个 Docker Registry（仅管理员）：

- 配置项：名称、仓库地址（如 `registry.example.com:5000`，不含协议）、用户名、密码、命名空间、是否启用
- 密码加密后存入数据库，列表与接口返回时对非管理员脱敏
- 编辑时密码留空表示保留原密码；保存前可点「测试连接」用 `docker login` 验证凭证——编辑已保存的仓库时即使密码框留空，也会用库中已保存的密码测试
- 用户名留空视为匿名仓库，测试连接会跳过登录校验；登录统一走 `--password-stdin`，不会在非 TTY 环境报交互式登录错误

流水线新增「推送镜像到仓库」步骤：

- 选择仓库，配置源镜像（留空用本次构建的镜像 tag）、目标镜像名（留空用项目镜像名）、目标 Tag（留空用构建 tag）
- 最终推送地址 = `仓库地址 / 命名空间 / 目标镜像名 : 目标Tag`
- 执行 `docker login` → `docker tag` → `docker push`，支持构建变量，构建取消时可中断

部署节点可选择镜像来源：

- **本地传输**（默认）：`docker save | SSH stdin | docker load`，无需仓库
- **镜像仓库**：远端用仓库凭证 `docker login` 后 `docker pull`，需先执行「推送镜像到仓库」步骤，拉取地址与推送默认规则一致

## 部署说明

部署节点执行时会：

1. 连接目标服务器；
2. 获取镜像：本地来源执行 `docker save <tag>` 经 SSH stdin 传给远端 `docker load`；仓库来源远端执行 `docker login` + `docker pull <tag>`；
3. 在部署目录写入 `.env`，包含 `APP_IMAGE` 和 `IMAGE_TAG`；
4. 按项目配置执行 `docker run` 或 `docker compose up -d --no-build`；
5. 按系统设置的保留数量截断版本清单并删除更旧镜像（默认 7 个，可配置）；
6. 记录部署结果，可用于回滚。

目标服务器需要安装 Docker，并且 SSH 用户需要有执行 Docker 命令的权限。

## 两步验证（TOTP）

在「账号设置」中，用户可自行开启两步验证：

- 开启需验证当前密码；系统生成 TOTP 密钥（加密存储），用验证器 App（Google Authenticator、Microsoft Authenticator、1Password 等）扫描配置 URI 或手动输入密钥绑定
- 输入验证器上的 6 位动态验证码确认启用，启用后生成 **10 个紧急恢复码**
- 恢复码以 bcrypt 哈希存储、**每个仅可使用一次**、重新生成后旧码立即失效，且只在生成时展示一次，请务必妥善保存
- 开启后登录流程：先输入账号密码 → 再输入 TOTP 验证码或恢复码；中间令牌仅 5 分钟有效且不能访问任何业务接口
- 关闭两步验证、重新生成恢复码都需要「当前密码 + 验证码（或恢复码）」

TOTP 采用 RFC 6238（SHA1 / 30 秒 / 6 位），允许前后各 30 秒的时钟偏差。若不慎丢失验证器且恢复码用尽，需由数据库管理员协助清理该用户的 2FA 记录。

## 数据与安全

- 所有数据默认保存在 `data/` 下。
- `.gitignore` 已忽略 `data/`，避免数据库、SSH 密钥和工作区被提交。
- `web/dist/` 不纳入 git，由 `make frontend` 构建前端时生成；后端通过 `go:embed` 使用该目录。
- 升级或迁移时，请整体备份 `data/` 目录。

## 开发注意事项

SQLite 使用单连接模式：

```go
sqlDB.SetMaxOpenConns(1)
```

二次开发时注意不要在 `rows.Next()` 循环中嵌套执行数据库查询或写入，否则可能导致锁等待。建议先收集结果，关闭 `rows` 后再处理。

前端开发：

```bash
cd frontend
npm install
npm run dev
```

修改前端后，执行 `make`（或 `make frontend` 再 `make build-xxx`）重新生成 `web/dist/` 并编译后端即可。
