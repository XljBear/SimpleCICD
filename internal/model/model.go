package model

// User 系统用户
type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"` // admin | developer
	CreatedAt    string `json:"created_at"`
	// TwoFactorEnabled 是否开启了两步验证（列表接口填充，其他接口可为零值）
	TwoFactorEnabled bool `json:"two_factor_enabled"`
}

// User2FA 用户的两步验证配置（密钥加密存储）
type User2FA struct {
	UserID    int64  `json:"user_id"`
	Secret    string `json:"secret"` // 加密存储，解密后为 base32 密钥
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
}

// RecoveryCode 紧急恢复码（只存 bcrypt 哈希，单次使用）
type RecoveryCode struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	CodeHash  string `json:"code_hash"`
	Used      bool   `json:"used"`
	CreatedAt string `json:"created_at"`
}

// SSHKey 用于拉源码和部署服务器的 SSH 密钥对
type SSHKey struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	CreatedAt  string `json:"created_at"`
}

// Project 项目
type Project struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	GitURL        string `json:"git_url"`
	Branch        string `json:"branch"` // 监听分支
	SSHKeyID      int64  `json:"ssh_key_id"`
	WebhookSecret string `json:"webhook_secret"`
	Dockerfile    string `json:"dockerfile"`
	ImageName     string `json:"image_name"` // 镜像基础名，不含 tag
	CreatedBy     int64  `json:"created_by"`
	CreatedAt     string `json:"created_at"`
	Enabled       bool   `json:"enabled"`

	// 项目级部署配置（同一台服务器可属于多个项目，部署目录/方式按项目区分）
	DeployPath     string        `json:"deploy_path"`
	ContainerName  string        `json:"container_name"`
	DeployType     string        `json:"deploy_type"` // run | compose
	PortMappings   []PortMapping `json:"port_mappings"`
	ComposeFile    string        `json:"compose_file"`
	ComposeService string        `json:"compose_service"`

	PipelineCount int64 `json:"pipeline_count,omitempty"`
	MemberCount   int64 `json:"member_count,omitempty"`
	// 构建摘要
	BuildCount         int64  `json:"build_count"`
	LastBuildID        int64  `json:"last_build_id"`
	LastBuildNo        int64  `json:"last_build_no"`
	LastBuildStatus    string `json:"last_build_status"`
	LastBuildAt        string `json:"last_build_at"`
	LastBuildStartedAt string `json:"last_build_started_at"`
	LastCommit         string `json:"last_commit"`
	LastImageTag       string `json:"last_image_tag"`
	// 当前登录用户在该项目上的权限：3=管理员 2=管理 1=构建 0=可见 -1=无
	MyPermission int `json:"my_permission"`
}

// ProjectMember 项目成员与权限
// permission: view(仅可见) | build(可触发构建) | manage(可管理项目/流水线/部署/回滚)
type ProjectMember struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"project_id"`
	UserID     int64  `json:"user_id"`
	Permission string `json:"permission"`
	Username   string `json:"username,omitempty"`
}

// ProjectVariable 项目级自定义构建变量，构建时可通过 ${变量名} 引用。
// name 只允许大写字母、数字和下划线，且不能与内置构建变量重名。
type ProjectVariable struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Name      string `json:"name"`
	Value     string `json:"value"`
	CreatedAt string `json:"created_at"`
}

// Step 流水线中的一个步骤
// type: script | docker_build | deploy | http_request | remote_shell | registry_push | zip_archive | transfer_files
type Step struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Command    string `json:"command"`     // script: 要执行的 shell 指令（支持多行）
	WorkingDir string `json:"working_dir"` // script: 工作目录，相对代码根目录
	Dockerfile string `json:"dockerfile"`  // docker_build: Dockerfile 路径
	Context    string `json:"context"`     // docker_build: 构建上下文
	// deploy: 目标服务器 ID 列表；留空表示部署到项目所有启用的服务器
	ServerIDs []int64 `json:"server_ids,omitempty"`

	// http_request: 自定义网络请求
	Method       string `json:"method,omitempty"`
	URL          string `json:"url,omitempty"`
	Headers      string `json:"headers,omitempty"` // 每行 "Key: Value"
	Body         string `json:"body,omitempty"`
	Timeout      int    `json:"timeout,omitempty"`       // 秒，默认 30
	ExpectStatus int    `json:"expect_status,omitempty"` // 0 表示接受 2xx

	// registry_push: 推送镜像到镜像仓库
	RegistryID  int64  `json:"registry_id,omitempty"`
	SourceImage string `json:"source_image,omitempty"` // 源镜像，默认用本次构建的 image_tag
	TargetImage string `json:"target_image,omitempty"` // 目标镜像名（不含 registry 地址和 tag），默认项目镜像名
	TargetTag   string `json:"target_tag,omitempty"`   // 目标 tag，默认用构建 tag 的 tag 部分
	// deploy: 镜像来源 local(docker save/load) | registry(远端 docker pull)
	ImageSource string `json:"image_source,omitempty"`

	// zip_archive / transfer_files: 均为构建工作区内的相对路径，禁止越界
	SourcePath  string `json:"source_path,omitempty"`  // 源文件或目录
	ArchivePath string `json:"archive_path,omitempty"` // zip 输出文件，必须也在构建目录下
	RemotePath  string `json:"remote_path,omitempty"`  // 远程目标目录；zip 步骤留空则只打包不上传
}

// Pipeline 流水线定义
type Pipeline struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Name      string `json:"name"`
	Steps     []Step `json:"steps"`
	// FailureSteps 失败流水线：主流程任意步骤失败时执行
	FailureSteps []Step `json:"failure_steps,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// Build 一次构建
type Build struct {
	ID           int64       `json:"id"`
	BuildNo      int64       `json:"build_no"`
	ProjectID    int64       `json:"project_id"`
	PipelineID   int64       `json:"pipeline_id"`
	PipelineName string      `json:"pipeline_name,omitempty"`
	ProjectName  string      `json:"project_name,omitempty"`
	Trigger      string      `json:"trigger"` // manual | webhook
	Branch       string      `json:"branch"`
	Commit       string      `json:"commit"`
	Status       string      `json:"status"` // queued | running | success | failed | canceled
	ImageTag     string      `json:"image_tag"`
	CreatedBy    int64       `json:"created_by"`
	Operator     string      `json:"operator,omitempty"`
	StartedAt    string      `json:"started_at"`
	FinishedAt   string      `json:"finished_at"`
	Steps        []BuildStep `json:"steps,omitempty"`
}

// BuildStep 构建中某一步的运行结果
type BuildStep struct {
	ID         int64  `json:"id"`
	BuildID    int64  `json:"build_id"`
	StepID     string `json:"step_id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"` // pending | running | success | failed | skipped
	Command    string `json:"command"`
	Output     string `json:"output"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
}

// PortMapping 端口映射：宿主机端口 -> 容器端口（协议 tcp/udp）
type PortMapping struct {
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol,omitempty"`
}

// DeployServer 部署目标服务器
type DeployServer struct {
	ID         int64   `json:"id"`
	ProjectID  int64   `json:"project_id"`  // 兼容：首个项目
	ProjectIDs []int64 `json:"project_ids"` // 关联的所有项目（多选）
	Name       string  `json:"name"`
	Host       string  `json:"host"`
	Port       int     `json:"port"`
	User       string  `json:"user"`
	AuthType   string  `json:"auth_type"` // key | password
	SSHKeyID   int64   `json:"ssh_key_id"`
	Password   string  `json:"password,omitempty"`
	Enabled    bool    `json:"enabled"`
}

// Registry 镜像仓库配置
type Registry struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Address   string `json:"address"` // 如 registry.example.com:5000，不含协议
	Username  string `json:"username"`
	Password  string `json:"password,omitempty"` // 返回时脱敏，保存时传明文
	Namespace string `json:"namespace"`          // 命名空间/组织，可为空
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
}

// DeployRecord 部署/回滚记录
type DeployRecord struct {
	ID         int64  `json:"id"`
	BuildID    int64  `json:"build_id"`
	ProjectID  int64  `json:"project_id"`
	ServerID   int64  `json:"server_id"`
	ServerName string `json:"server_name"`
	ImageTag   string `json:"image_tag"`
	Action     string `json:"action"` // deploy | rollback
	Status     string `json:"status"` // success | failed
	Operator   string `json:"operator"`
	Output     string `json:"output"`
	CreatedAt  string `json:"created_at"`
}
