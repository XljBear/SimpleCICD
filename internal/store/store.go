package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cicd/internal/model"
	"cicd/internal/util"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := util.EnsureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// 单连接避免 SQLite 写锁竞争；CI 写入量小，足够
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'developer',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ssh_keys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			private_key TEXT NOT NULL,
			public_key TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			git_url TEXT NOT NULL,
			branch TEXT NOT NULL DEFAULT 'main',
			ssh_key_id INTEGER NOT NULL DEFAULT 0,
			webhook_secret TEXT NOT NULL DEFAULT '',
			dockerfile TEXT NOT NULL DEFAULT 'Dockerfile',
			image_name TEXT NOT NULL DEFAULT '',
			created_by INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			deploy_path TEXT NOT NULL DEFAULT '',
			container_name TEXT NOT NULL DEFAULT '',
			deploy_type TEXT NOT NULL DEFAULT 'run',
			port_mappings TEXT NOT NULL DEFAULT '[]',
			compose_file TEXT NOT NULL DEFAULT 'docker-compose.yml',
			compose_service TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			permission TEXT NOT NULL DEFAULT 'view',
			UNIQUE(project_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS pipelines (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			steps TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS builds (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			build_no INTEGER NOT NULL DEFAULT 0,
			project_id INTEGER NOT NULL,
			pipeline_id INTEGER NOT NULL,
			pipeline_name TEXT NOT NULL DEFAULT '',
			trigger TEXT NOT NULL DEFAULT 'manual',
			branch TEXT NOT NULL DEFAULT '',
			commit_hash TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'queued',
			image_tag TEXT NOT NULL DEFAULT '',
			created_by INTEGER NOT NULL DEFAULT 0,
			operator TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL DEFAULT '',
			finished_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS build_steps (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			build_id INTEGER NOT NULL,
			step_id TEXT NOT NULL,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			command TEXT NOT NULL DEFAULT '',
			output TEXT NOT NULL DEFAULT '',
			started_at TEXT NOT NULL DEFAULT '',
			finished_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS deploy_servers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL DEFAULT 22,
			user TEXT NOT NULL DEFAULT 'root',
			ssh_key_id INTEGER NOT NULL DEFAULT 0,
			deploy_path TEXT NOT NULL DEFAULT '',
			container_name TEXT NOT NULL DEFAULT '',
			host_port INTEGER NOT NULL DEFAULT 0,
			container_port INTEGER NOT NULL DEFAULT 0,
			auth_type TEXT NOT NULL DEFAULT 'key',
			password TEXT NOT NULL DEFAULT '',
			deploy_type TEXT NOT NULL DEFAULT 'run',
			port_mappings TEXT NOT NULL DEFAULT '[]',
			compose_file TEXT NOT NULL DEFAULT 'docker-compose.yml',
			compose_service TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE IF NOT EXISTS server_projects (
			server_id INTEGER NOT NULL,
			project_id INTEGER NOT NULL,
			PRIMARY KEY(server_id, project_id)
		)`,
		`CREATE TABLE IF NOT EXISTS deploy_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			build_id INTEGER NOT NULL DEFAULT 0,
			project_id INTEGER NOT NULL,
			server_id INTEGER NOT NULL,
			server_name TEXT NOT NULL DEFAULT '',
			image_tag TEXT NOT NULL,
			action TEXT NOT NULL DEFAULT 'deploy',
			status TEXT NOT NULL DEFAULT 'success',
			operator TEXT NOT NULL DEFAULT '',
			output TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS project_variables (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			value TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			UNIQUE(project_id, name)
		)`,
		`CREATE TABLE IF NOT EXISTS user_2fa (
			user_id INTEGER PRIMARY KEY,
			secret TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS recovery_codes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			code_hash TEXT NOT NULL,
			used INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_recovery_user ON recovery_codes(user_id)`,
		`CREATE TABLE IF NOT EXISTS registries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			address TEXT NOT NULL,
			username TEXT NOT NULL DEFAULT '',
			password TEXT NOT NULL DEFAULT '',
			namespace TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_members_user ON project_members(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_builds_project ON builds(project_id, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_steps_build ON build_steps(build_id, id)`,
		`CREATE INDEX IF NOT EXISTS idx_records_project ON deploy_records(project_id, id DESC)`,
	}
	for _, q := range ddl {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// 旧库兼容：补齐新增列
	for _, alter := range []string{
		`ALTER TABLE projects ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE deploy_servers ADD COLUMN auth_type TEXT NOT NULL DEFAULT 'key'`,
		`ALTER TABLE deploy_servers ADD COLUMN password TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE deploy_servers ADD COLUMN deploy_type TEXT NOT NULL DEFAULT 'run'`,
		`ALTER TABLE deploy_servers ADD COLUMN port_mappings TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE deploy_servers ADD COLUMN compose_file TEXT NOT NULL DEFAULT 'docker-compose.yml'`,
		`ALTER TABLE deploy_servers ADD COLUMN compose_service TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE projects ADD COLUMN deploy_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE projects ADD COLUMN container_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE projects ADD COLUMN deploy_type TEXT NOT NULL DEFAULT 'run'`,
		`ALTER TABLE projects ADD COLUMN port_mappings TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE projects ADD COLUMN compose_file TEXT NOT NULL DEFAULT 'docker-compose.yml'`,
		`ALTER TABLE projects ADD COLUMN compose_service TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE builds ADD COLUMN build_no INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE pipelines ADD COLUMN failure_steps TEXT NOT NULL DEFAULT '[]'`,
	} {
		if _, err := s.db.Exec(alter); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// 存量构建按项目内创建顺序回填编号；新构建由插入 SQL 计算下一个编号。
	_, _ = s.db.Exec(`UPDATE builds SET build_no = (
		SELECT COUNT(*) FROM builds b WHERE b.project_id = builds.project_id AND b.id <= builds.id
	) WHERE build_no = 0`)
	_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_builds_project_no ON builds(project_id, build_no)`)
	// 同一项目同一分支同一 commit 只允许一次 Webhook 构建，避免并发重复触发。
	// 若旧库已存在重复记录，SQLite 会拒绝创建该索引；此处不影响服务启动。
	_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_builds_webhook_commit
		ON builds(project_id, branch, commit_hash)
		WHERE trigger='webhook' AND commit_hash<>''`)

	// 一次性迁移：把旧服务器上配置的部署目录/方式等回填到关联项目，避免升级后配置丢失
	var migrated string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key='deploy_cfg_migrated'`).Scan(&migrated)
	if migrated != "1" {
		type serverDeploy struct {
			pid                                       int64
			path, cname, dtype, pmap, cfile, cservice string
		}
		items := []serverDeploy{}
		rows, err := s.db.Query(`SELECT id,project_id,deploy_path,container_name,deploy_type,port_mappings,compose_file,compose_service
			FROM deploy_servers ORDER BY id`)
		if err == nil {
			for rows.Next() {
				var sid int64
				var it serverDeploy
				if rows.Scan(&sid, &it.pid, &it.path, &it.cname, &it.dtype, &it.pmap, &it.cfile, &it.cservice) == nil && it.pid > 0 {
					items = append(items, it)
				}
			}
			rows.Close() // 单连接模式：先释放结果集再写入
		}
		for _, it := range items {
			_, _ = s.db.Exec(`UPDATE projects SET deploy_path=?,container_name=?,deploy_type=?,port_mappings=?,compose_file=?,compose_service=?
				WHERE id=? AND deploy_path=''`, it.path, it.cname, it.dtype, it.pmap, it.cfile, it.cservice, it.pid)
		}
		_, _ = s.db.Exec(`INSERT INTO settings(key,value) VALUES('deploy_cfg_migrated','1')
			ON CONFLICT(key) DO UPDATE SET value='1'`)
	}
	return nil
}

func (s *Store) Exec(q string, args ...any) (sql.Result, error) { return s.db.Exec(q, args...) }
func (s *Store) Query(q string, args ...any) (*sql.Rows, error) { return s.db.Query(q, args...) }
func (s *Store) QueryRow(q string, args ...any) *sql.Row        { return s.db.QueryRow(q, args...) }

// ---------- settings ----------

func (s *Store) GetSetting(key string) string {
	var v string
	if err := s.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return ""
	}
	return v
}
func (s *Store) SetSetting(key, value string) error {
	_, err := s.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ---------- registries ----------

func scanRegistry(sc interface{ Scan(...any) error }) (*model.Registry, error) {
	r := &model.Registry{}
	var enabled int
	err := sc.Scan(&r.ID, &r.Name, &r.Address, &r.Username, &r.Password, &r.Namespace, &enabled, &r.CreatedAt)
	r.Enabled = enabled == 1
	r.Password = util.DecryptSecret(r.Password)
	return r, err
}

func (s *Store) ListRegistries() ([]model.Registry, error) {
	rows, err := s.Query(`SELECT id,name,address,username,password,namespace,enabled,created_at FROM registries ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Registry{}
	for rows.Next() {
		r, err := scanRegistry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) GetRegistry(id int64) (*model.Registry, error) {
	return scanRegistry(s.QueryRow(`SELECT id,name,address,username,password,namespace,enabled,created_at FROM registries WHERE id=?`, id))
}

func (s *Store) SaveRegistry(r *model.Registry) (int64, error) {
	enc, err := util.EncryptSecret(r.Password)
	if err != nil {
		return 0, err
	}
	e := 0
	if r.Enabled {
		e = 1
	}
	if r.ID > 0 {
		// 密码留空表示不修改已有密码
		if r.Password == "" {
			_, err = s.Exec(`UPDATE registries SET name=?,address=?,username=?,namespace=?,enabled=? WHERE id=?`,
				r.Name, r.Address, r.Username, r.Namespace, e, r.ID)
			return r.ID, err
		}
		_, err = s.Exec(`UPDATE registries SET name=?,address=?,username=?,password=?,namespace=?,enabled=? WHERE id=?`,
			r.Name, r.Address, r.Username, enc, r.Namespace, e, r.ID)
		return r.ID, err
	}
	res, err := s.Exec(`INSERT INTO registries(name,address,username,password,namespace,enabled,created_at) VALUES(?,?,?,?,?,?,?)`,
		r.Name, r.Address, r.Username, enc, r.Namespace, e, util.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteRegistry(id int64) error {
	_, err := s.Exec(`DELETE FROM registries WHERE id=?`, id)
	return err
}

// ---------- project variables ----------

func (s *Store) ListProjectVariables(projectID int64) ([]model.ProjectVariable, error) {
	rows, err := s.Query(`SELECT id,project_id,name,value,created_at FROM project_variables WHERE project_id=? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProjectVariable{}
	for rows.Next() {
		var v model.ProjectVariable
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.Name, &v.Value, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetProjectVariable(id int64) (*model.ProjectVariable, error) {
	var v model.ProjectVariable
	err := s.QueryRow(`SELECT id,project_id,name,value,created_at FROM project_variables WHERE id=?`, id).
		Scan(&v.ID, &v.ProjectID, &v.Name, &v.Value, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Store) SaveProjectVariable(v *model.ProjectVariable) (int64, error) {
	if v.ID > 0 {
		_, err := s.Exec(`UPDATE project_variables SET name=?,value=? WHERE id=? AND project_id=?`,
			v.Name, v.Value, v.ID, v.ProjectID)
		return v.ID, err
	}
	res, err := s.Exec(`INSERT INTO project_variables(project_id,name,value,created_at) VALUES(?,?,?,?)`,
		v.ProjectID, v.Name, v.Value, util.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteProjectVariable(id int64) error {
	_, err := s.Exec(`DELETE FROM project_variables WHERE id=?`, id)
	return err
}

// ---------- 2FA ----------

func (s *Store) Get2FA(userID int64) (*model.User2FA, error) {
	var v model.User2FA
	var enabled int
	err := s.QueryRow(`SELECT user_id,secret,enabled,created_at FROM user_2fa WHERE user_id=?`, userID).
		Scan(&v.UserID, &v.Secret, &enabled, &v.CreatedAt)
	if err != nil {
		return nil, err
	}
	v.Enabled = enabled == 1
	v.Secret = util.DecryptSecret(v.Secret)
	return &v, nil
}

// Save2FA 保存用户的 2FA 配置（密钥加密存储）。存在则更新（含 enabled=false 的关闭操作）。
func (s *Store) Save2FA(v *model.User2FA) error {
	enc, err := util.EncryptSecret(v.Secret)
	if err != nil {
		return err
	}
	e := 0
	if v.Enabled {
		e = 1
	}
	_, err = s.Exec(`INSERT INTO user_2fa(user_id,secret,enabled,created_at) VALUES(?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET secret=excluded.secret, enabled=excluded.enabled`,
		v.UserID, enc, e, util.Now())
	return err
}

func (s *Store) Delete2FA(userID int64) error {
	_, err := s.Exec(`DELETE FROM user_2fa WHERE user_id=?`, userID)
	return err
}

func (s *Store) DeleteRecoveryCodes(userID int64) error {
	_, err := s.Exec(`DELETE FROM recovery_codes WHERE user_id=?`, userID)
	return err
}

func (s *Store) CreateRecoveryCodes(userID int64, hashes []string) error {
	for _, h := range hashes {
		if _, err := s.Exec(`INSERT INTO recovery_codes(user_id,code_hash,created_at) VALUES(?,?,?)`,
			userID, h, util.Now()); err != nil {
			return err
		}
	}
	return nil
}

// ListRecoveryCodes 返回用户未使用的恢复码（含哈希，供校验时比对）。
func (s *Store) ListRecoveryCodes(userID int64) ([]model.RecoveryCode, error) {
	rows, err := s.Query(`SELECT id,user_id,code_hash,used,created_at FROM recovery_codes WHERE user_id=? AND used=0 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RecoveryCode{}
	for rows.Next() {
		var c model.RecoveryCode
		var used int
		if err := rows.Scan(&c.ID, &c.UserID, &c.CodeHash, &used, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Used = used == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) MarkRecoveryCodeUsed(id int64) error {
	_, err := s.Exec(`UPDATE recovery_codes SET used=1 WHERE id=?`, id)
	return err
}

func (s *Store) CountUnusedRecoveryCodes(userID int64) int {
	var n int
	_ = s.QueryRow(`SELECT COUNT(*) FROM recovery_codes WHERE user_id=? AND used=0`, userID).Scan(&n)
	return n
}

// ListEnabled2FAUserIDs 返回所有已开启两步验证的用户 ID。
func (s *Store) ListEnabled2FAUserIDs() map[int64]bool {
	out := map[int64]bool{}
	rows, err := s.Query(`SELECT user_id FROM user_2fa WHERE enabled=1`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// ---------- users ----------

func (s *Store) GetUserByUsername(name string) (*model.User, error) {
	u := &model.User{}
	err := s.QueryRow(`SELECT id,username,password_hash,role,created_at FROM users WHERE username=?`, name).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}
func (s *Store) GetUserByID(id int64) (*model.User, error) {
	u := &model.User{}
	err := s.QueryRow(`SELECT id,username,password_hash,role,created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}
func (s *Store) ListUsers() ([]model.User, error) {
	rows, err := s.Query(`SELECT id,username,role,created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.User{}
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
func (s *Store) CreateUser(username, hash, role string) (int64, error) {
	r, err := s.Exec(`INSERT INTO users(username,password_hash,role,created_at) VALUES(?,?,?,?)`,
		username, hash, role, util.Now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) DeleteUser(id int64) error {
	_, err := s.Exec(`DELETE FROM users WHERE id=?`, id)
	if err != nil {
		return err
	}
	_, err = s.Exec(`DELETE FROM project_members WHERE user_id=?`, id)
	return err
}
func (s *Store) SetUserRole(id int64, role string) error {
	_, err := s.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	return err
}

// UpdateUser 更新用户名和/或密码哈希；空字符串表示保持原值。
func (s *Store) UpdateUser(id int64, username, hash string) error {
	sets := []string{}
	args := []any{}
	if username != "" {
		sets = append(sets, `username=?`)
		args = append(args, username)
	}
	if hash != "" {
		sets = append(sets, `password_hash=?`)
		args = append(args, hash)
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, id)
	_, err := s.Exec(`UPDATE users SET `+strings.Join(sets, ",")+` WHERE id=?`, args...)
	return err
}
func (s *Store) CountUsers() int {
	var n int
	_ = s.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

// ---------- ssh keys ----------

func scanKey(sc interface{ Scan(...any) error }) (*model.SSHKey, error) {
	k := &model.SSHKey{}
	err := sc.Scan(&k.ID, &k.Name, &k.PrivateKey, &k.PublicKey, &k.CreatedAt)
	return k, err
}
func (s *Store) ListKeys() ([]model.SSHKey, error) {
	rows, err := s.Query(`SELECT id,name,private_key,public_key,created_at FROM ssh_keys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SSHKey{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}
func (s *Store) GetKey(id int64) (*model.SSHKey, error) {
	return scanKey(s.QueryRow(`SELECT id,name,private_key,public_key,created_at FROM ssh_keys WHERE id=?`, id))
}
func (s *Store) CreateKey(k *model.SSHKey) (int64, error) {
	r, err := s.Exec(`INSERT INTO ssh_keys(name,private_key,public_key,created_at) VALUES(?,?,?,?)`,
		k.Name, k.PrivateKey, k.PublicKey, util.Now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) DeleteKey(id int64) error {
	_, err := s.Exec(`DELETE FROM ssh_keys WHERE id=?`, id)
	return err
}

// ---------- projects ----------

func scanProject(sc interface{ Scan(...any) error }) (*model.Project, error) {
	p := &model.Project{}
	var enabled int
	var mappings string
	err := sc.Scan(&p.ID, &p.Name, &p.Description, &p.GitURL, &p.Branch, &p.SSHKeyID,
		&p.WebhookSecret, &p.Dockerfile, &p.ImageName, &p.CreatedBy, &p.CreatedAt, &enabled,
		&p.DeployPath, &p.ContainerName, &p.DeployType, &mappings, &p.ComposeFile, &p.ComposeService)
	p.Enabled = enabled == 1
	if json.Unmarshal([]byte(mappings), &p.PortMappings) != nil || p.PortMappings == nil {
		p.PortMappings = []model.PortMapping{}
	}
	return p, err
}

const projectCols = `id,name,description,git_url,branch,ssh_key_id,webhook_secret,dockerfile,image_name,created_by,created_at,enabled,
	deploy_path,container_name,deploy_type,port_mappings,compose_file,compose_service`

func (s *Store) GetProject(id int64) (*model.Project, error) {
	return scanProject(s.QueryRow(`SELECT `+projectCols+` FROM projects WHERE id=?`, id))
}

// ListProjects: 管理员看全部，开发人员只看被授权的
func (s *Store) ListProjects(userID int64, isAdmin bool) ([]model.Project, error) {
	q := `SELECT p.id,p.name,p.description,p.git_url,p.branch,p.ssh_key_id,
		p.webhook_secret,p.dockerfile,p.image_name,p.created_by,p.created_at,p.enabled,
		p.deploy_path,p.container_name,p.deploy_type,p.port_mappings,p.compose_file,p.compose_service
		FROM projects p`
	args := []any{}
	if !isAdmin {
		q += ` JOIN project_members m ON m.project_id=p.id WHERE m.user_id=?`
		args = append(args, userID)
	}
	q += ` ORDER BY p.id DESC`
	rows, err := s.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close() // 单连接模式下必须先释放结果集
	for i := range out {
		_ = s.QueryRow(`SELECT COUNT(*) FROM pipelines WHERE project_id=?`, out[i].ID).Scan(&out[i].PipelineCount)
		_ = s.QueryRow(`SELECT COUNT(*) FROM project_members WHERE project_id=?`, out[i].ID).Scan(&out[i].MemberCount)
		// 构建总数与最近一次构建的摘要（状态 / 时间 / commit / 镜像 tag）
		_ = s.QueryRow(`SELECT COUNT(*) FROM builds WHERE project_id=?`, out[i].ID).Scan(&out[i].BuildCount)
		_ = s.QueryRow(`SELECT id,build_no,status,COALESCE(finished_at,started_at),commit_hash,image_tag,started_at FROM builds
			WHERE project_id=? ORDER BY id DESC LIMIT 1`, out[i].ID).
			Scan(&out[i].LastBuildID, &out[i].LastBuildNo, &out[i].LastBuildStatus, &out[i].LastBuildAt, &out[i].LastCommit, &out[i].LastImageTag, &out[i].LastBuildStartedAt)
	}
	return out, nil
}
func (s *Store) CreateProject(p *model.Project) (int64, error) {
	e := 1
	if !p.Enabled {
		e = 0
	}
	mb, _ := json.Marshal(p.PortMappings)
	if p.DeployType == "" {
		p.DeployType = "run"
	}
	if p.ComposeFile == "" {
		p.ComposeFile = "docker-compose.yml"
	}
	r, err := s.Exec(`INSERT INTO projects(name,description,git_url,branch,ssh_key_id,
		webhook_secret,dockerfile,image_name,created_by,created_at,enabled,
		deploy_path,container_name,deploy_type,port_mappings,compose_file,compose_service)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.Name, p.Description, p.GitURL, p.Branch, p.SSHKeyID, p.WebhookSecret,
		p.Dockerfile, p.ImageName, p.CreatedBy, util.Now(), e,
		p.DeployPath, p.ContainerName, p.DeployType, string(mb), p.ComposeFile, p.ComposeService)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) UpdateProject(p *model.Project) error {
	e := 1
	if !p.Enabled {
		e = 0
	}
	mb, _ := json.Marshal(p.PortMappings)
	if p.DeployType == "" {
		p.DeployType = "run"
	}
	if p.ComposeFile == "" {
		p.ComposeFile = "docker-compose.yml"
	}
	_, err := s.Exec(`UPDATE projects SET name=?,description=?,git_url=?,branch=?,ssh_key_id=?,
		webhook_secret=?,dockerfile=?,image_name=?,enabled=?,
		deploy_path=?,container_name=?,deploy_type=?,port_mappings=?,compose_file=?,compose_service=? WHERE id=?`,
		p.Name, p.Description, p.GitURL, p.Branch, p.SSHKeyID, p.WebhookSecret,
		p.Dockerfile, p.ImageName, e,
		p.DeployPath, p.ContainerName, p.DeployType, string(mb), p.ComposeFile, p.ComposeService, p.ID)
	return err
}
func (s *Store) DeleteProject(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM project_members WHERE project_id=?`,
		`DELETE FROM pipelines WHERE project_id=?`,
		`DELETE FROM deploy_records WHERE project_id=?`,
		`DELETE FROM builds WHERE project_id=?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	// 移除服务器与该项目的多对多关联；不再关联任何项目的服务器一并删除
	if _, err := tx.Exec(`DELETE FROM server_projects WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM deploy_servers WHERE project_id=? AND
		NOT EXISTS (SELECT 1 FROM server_projects sp WHERE sp.server_id=deploy_servers.id)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM projects WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) EnsureWebhookSecret(id int64, secret string) error {
	_, err := s.Exec(`UPDATE projects SET webhook_secret=? WHERE id=? AND webhook_secret=''`, secret, id)
	return err
}

// UpdateWebhookSecret 无条件重置项目的 Webhook Secret。
func (s *Store) UpdateWebhookSecret(id int64, secret string) error {
	_, err := s.Exec(`UPDATE projects SET webhook_secret=? WHERE id=?`, secret, id)
	return err
}

// ---------- members ----------

func (s *Store) ListMembers(projectID int64) ([]model.ProjectMember, error) {
	rows, err := s.Query(`SELECT m.id,m.project_id,m.user_id,m.permission,u.username
		FROM project_members m JOIN users u ON u.id=m.user_id WHERE m.project_id=? ORDER BY m.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ProjectMember{}
	for rows.Next() {
		var m model.ProjectMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.UserID, &m.Permission, &m.Username); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *Store) SetMember(projectID, userID int64, permission string) error {
	_, err := s.Exec(`INSERT INTO project_members(project_id,user_id,permission) VALUES(?,?,?)
		ON CONFLICT(project_id,user_id) DO UPDATE SET permission=excluded.permission`,
		projectID, userID, permission)
	return err
}
func (s *Store) RemoveMember(projectID, userID int64) error {
	_, err := s.Exec(`DELETE FROM project_members WHERE project_id=? AND user_id=?`, projectID, userID)
	return err
}

// Can 返回用户在项目上的权限等级： admin=3 manage=2 build=1 view=0，无权限=-1
func (s *Store) Can(userID int64, role string, projectID int64) int {
	if role == "admin" {
		return 3
	}
	var p string
	if err := s.QueryRow(`SELECT permission FROM project_members WHERE project_id=? AND user_id=?`,
		projectID, userID).Scan(&p); err != nil {
		return -1
	}
	switch p {
	case "manage":
		return 2
	case "build":
		return 1
	case "view":
		return 0
	}
	return -1
}

// ---------- pipelines ----------

func (s *Store) ListPipelines(projectID int64) ([]model.Pipeline, error) {
	rows, err := s.Query(`SELECT id,project_id,name,steps,failure_steps,created_at,updated_at FROM pipelines
		WHERE project_id=? ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Pipeline{}
	for rows.Next() {
		p, err := scanPipeline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}
func scanPipeline(sc interface{ Scan(...any) error }) (*model.Pipeline, error) {
	p := &model.Pipeline{}
	var steps, failureSteps string
	if err := sc.Scan(&p.ID, &p.ProjectID, &p.Name, &steps, &failureSteps, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(steps), &p.Steps); err != nil {
		p.Steps = []model.Step{}
	}
	if err := json.Unmarshal([]byte(failureSteps), &p.FailureSteps); err != nil {
		p.FailureSteps = []model.Step{}
	}
	return p, nil
}
func (s *Store) GetPipeline(id int64) (*model.Pipeline, error) {
	return scanPipeline(s.QueryRow(`SELECT id,project_id,name,steps,failure_steps,created_at,updated_at FROM pipelines WHERE id=?`, id))
}
func (s *Store) SavePipeline(p *model.Pipeline) (int64, error) {
	if p.Steps == nil {
		p.Steps = []model.Step{}
	}
	if p.FailureSteps == nil {
		p.FailureSteps = []model.Step{}
	}
	b, err := json.Marshal(p.Steps)
	if err != nil {
		return 0, err
	}
	fb, err := json.Marshal(p.FailureSteps)
	if err != nil {
		return 0, err
	}
	if p.ID > 0 {
		_, err = s.Exec(`UPDATE pipelines SET name=?,steps=?,failure_steps=?,updated_at=? WHERE id=? AND project_id=?`,
			p.Name, string(b), string(fb), util.Now(), p.ID, p.ProjectID)
		return p.ID, err
	}
	r, err := s.Exec(`INSERT INTO pipelines(project_id,name,steps,failure_steps,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		p.ProjectID, p.Name, string(b), string(fb), util.Now(), util.Now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) DeletePipeline(id int64) error {
	_, err := s.Exec(`DELETE FROM pipelines WHERE id=?`, id)
	return err
}

// ---------- builds ----------

func (s *Store) CreateBuild(b *model.Build) (int64, error) {
	r, err := s.Exec(`INSERT INTO builds(build_no,project_id,pipeline_id,pipeline_name,trigger,branch,
		commit_hash,status,created_by,operator,started_at)
		VALUES((SELECT COALESCE(MAX(build_no),0)+1 FROM builds WHERE project_id=?),?,?,?,?,?,?,?,?,?,?)`,
		b.ProjectID, b.ProjectID, b.PipelineID, b.PipelineName, b.Trigger, b.Branch, b.Commit,
		"queued", b.CreatedBy, b.Operator, util.Now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func scanBuild(sc interface{ Scan(...any) error }) (*model.Build, error) {
	b := &model.Build{}
	err := sc.Scan(&b.ID, &b.BuildNo, &b.ProjectID, &b.PipelineID, &b.PipelineName, &b.Trigger, &b.Branch,
		&b.Commit, &b.Status, &b.ImageTag, &b.CreatedBy, &b.Operator, &b.StartedAt, &b.FinishedAt)
	return b, err
}
func (s *Store) GetBuild(id int64) (*model.Build, error) {
	return scanBuild(s.QueryRow(`SELECT id,build_no,project_id,pipeline_id,pipeline_name,trigger,branch,
		commit_hash,status,image_tag,created_by,operator,started_at,finished_at FROM builds WHERE id=?`, id))
}
func (s *Store) ListBuilds(projectID int64, limit int) ([]model.Build, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Query(`SELECT id,build_no,project_id,pipeline_id,pipeline_name,trigger,branch,
		commit_hash,status,image_tag,created_by,operator,started_at,finished_at FROM builds
		WHERE project_id=? ORDER BY id DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Build{}
	for rows.Next() {
		b, err := scanBuild(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

// ListActiveBuildIDsByProject 返回该项目仍在排队或运行的其它构建 ID。
func (s *Store) ListActiveBuildIDsByProject(projectID, excludeID int64) ([]int64, error) {
	rows, err := s.Query(`SELECT id FROM builds WHERE project_id=? AND id<>? AND status IN ('queued','running') ORDER BY id`, projectID, excludeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) UpdateBuildStatus(id int64, status string) error {
	q := `UPDATE builds SET status=?`
	args := []any{status}
	if status != "running" && status != "queued" {
		q += `, finished_at=?`
		args = append(args, util.Now())
	}
	q += ` WHERE id=?`
	args = append(args, id)
	_, err := s.Exec(q, args...)
	return err
}
func (s *Store) UpdateBuildResult(id int64, commit, tag string) error {
	_, err := s.Exec(`UPDATE builds SET commit_hash=?,image_tag=? WHERE id=?`, commit, tag, id)
	return err
}

func (s *Store) CreateBuildStep(st *model.BuildStep) (int64, error) {
	started := st.StartedAt
	if started == "" {
		started = util.Now()
	}
	r, err := s.Exec(`INSERT INTO build_steps(build_id,step_id,name,type,status,command,started_at)
		VALUES(?,?,?,?,?,?,?)`, st.BuildID, st.StepID, st.Name, st.Type, st.Status, st.Command, started)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func (s *Store) UpdateBuildStep(id int64, status, started, finished string) error {
	q := `UPDATE build_steps SET status=?`
	args := []any{status}
	if started != "" {
		q += `,started_at=?`
		args = append(args, started)
	}
	if finished != "" {
		q += `,finished_at=?`
		args = append(args, finished)
	}
	q += ` WHERE id=?`
	args = append(args, id)
	_, err := s.Exec(q, args...)
	return err
}
func (s *Store) AppendStepOutput(id int64, text string) error {
	_, err := s.Exec(`UPDATE build_steps SET output=output || ? WHERE id=?`, text, id)
	return err
}
func (s *Store) ListBuildSteps(buildID int64) ([]model.BuildStep, error) {
	rows, err := s.Query(`SELECT id,build_id,step_id,name,type,status,command,output,started_at,finished_at
		FROM build_steps WHERE build_id=? ORDER BY id`, buildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BuildStep{}
	for rows.Next() {
		var st model.BuildStep
		if err := rows.Scan(&st.ID, &st.BuildID, &st.StepID, &st.Name, &st.Type, &st.Status,
			&st.Command, &st.Output, &st.StartedAt, &st.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// ---------- deploy servers ----------

// 部署配置已迁移到项目级；服务器上仍保留这些历史列但不读写
const serverCols = `id,project_id,name,host,port,user,auth_type,ssh_key_id,password,enabled`

func scanServer(sc interface{ Scan(...any) error }) (*model.DeployServer, error) {
	s := &model.DeployServer{}
	var enabled int
	if err := sc.Scan(&s.ID, &s.ProjectID, &s.Name, &s.Host, &s.Port, &s.User, &s.AuthType, &s.SSHKeyID,
		&s.Password, &enabled); err != nil {
		return nil, err
	}
	s.Enabled = enabled == 1
	return s, nil
}

// projectIDs 读取服务器关联的所有项目；无关联时回退到 project_id（兼容旧数据）
func (s *Store) projectIDs(serverID, fallback int64) []int64 {
	rows, err := s.Query(`SELECT project_id FROM server_projects WHERE server_id=? ORDER BY project_id`, serverID)
	if err == nil {
		out := []int64{}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				out = append(out, id)
			}
		}
		rows.Close()
		if len(out) > 0 {
			return out
		}
	}
	if fallback > 0 {
		return []int64{fallback}
	}
	return []int64{}
}
func (s *Store) fillProjectIDs(list []model.DeployServer) {
	for i := range list {
		list[i].ProjectIDs = s.projectIDs(list[i].ID, list[i].ProjectID)
	}
}

func (s *Store) ListServers(projectID int64) ([]model.DeployServer, error) {
	// 关联表优先，同时兼容直接挂在 project_id 上的旧数据
	rows, err := s.Query(`SELECT DISTINCT `+prefixCols("d", serverCols)+` FROM deploy_servers d
		LEFT JOIN server_projects sp ON sp.server_id=d.id
		WHERE d.project_id=? OR sp.project_id=? ORDER BY d.id`, projectID, projectID)
	if err != nil {
		return nil, err
	}
	out := []model.DeployServer{}
	for rows.Next() {
		v, err := scanServer(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	s.fillProjectIDs(out)
	return out, nil
}

// prefixCols 给列列表加表前缀（用于 JOIN 查询）
func prefixCols(prefix, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = prefix + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ",")
}

// ListAllServers 列出全部服务器（独立管理页用）
func (s *Store) ListAllServers() ([]model.DeployServer, error) {
	rows, err := s.Query(`SELECT ` + serverCols + ` FROM deploy_servers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	out := []model.DeployServer{}
	for rows.Next() {
		v, err := scanServer(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	s.fillProjectIDs(out)
	return out, nil
}
func (s *Store) GetServer(id int64) (*model.DeployServer, error) {
	v, err := scanServer(s.QueryRow(`SELECT `+serverCols+` FROM deploy_servers WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	v.ProjectIDs = s.projectIDs(v.ID, v.ProjectID)
	return v, nil
}
func (s *Store) SaveServer(v *model.DeployServer) (int64, error) {
	e := 0
	if v.Enabled {
		e = 1
	}
	if v.Port == 0 {
		v.Port = 22
	}
	if v.User == "" {
		v.User = "root"
	}
	if v.AuthType == "" {
		v.AuthType = "key"
	}
	ids := v.ProjectIDs
	if len(ids) == 0 && v.ProjectID > 0 {
		ids = []int64{v.ProjectID}
	}
	if len(ids) > 0 {
		seen := map[int64]bool{}
		uniq := []int64{}
		for _, id := range ids {
			if id > 0 && !seen[id] {
				seen[id] = true
				uniq = append(uniq, id)
			}
		}
		ids = uniq
	}
	mainProject := int64(0)
	if len(ids) > 0 {
		mainProject = ids[0]
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var serverID int64
	if v.ID > 0 {
		serverID = v.ID
		_, err = tx.Exec(`UPDATE deploy_servers SET project_id=?,name=?,host=?,port=?,user=?,auth_type=?,ssh_key_id=?,
			password=?,enabled=? WHERE id=?`,
			mainProject, v.Name, v.Host, v.Port, v.User, v.AuthType, v.SSHKeyID, v.Password, e, v.ID)
		if err != nil {
			return 0, err
		}
	} else {
		r, err := tx.Exec(`INSERT INTO deploy_servers(project_id,name,host,port,user,auth_type,ssh_key_id,
			password,enabled) VALUES(?,?,?,?,?,?,?,?,?)`,
			mainProject, v.Name, v.Host, v.Port, v.User, v.AuthType, v.SSHKeyID, v.Password, e)
		if err != nil {
			return 0, err
		}
		serverID, err = r.LastInsertId()
		if err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM server_projects WHERE server_id=?`, serverID); err != nil {
		return 0, err
	}
	for _, pid := range ids {
		if _, err := tx.Exec(`INSERT INTO server_projects(server_id,project_id) VALUES(?,?)`, serverID, pid); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return serverID, nil
}
func (s *Store) DeleteServer(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM server_projects WHERE server_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM deploy_servers WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- deploy records ----------

func (s *Store) CreateRecord(r *model.DeployRecord) (int64, error) {
	res, err := s.Exec(`INSERT INTO deploy_records(build_id,project_id,server_id,server_name,
		image_tag,action,status,operator,output,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.BuildID, r.ProjectID, r.ServerID, r.ServerName, r.ImageTag, r.Action,
		r.Status, r.Operator, r.Output, util.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
func (s *Store) ListRecords(projectID, buildID int64, limit int) ([]model.DeployRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	q := `SELECT id,build_id,project_id,server_id,server_name,image_tag,action,status,operator,output,created_at
		FROM deploy_records WHERE project_id=?`
	args := []any{projectID}
	if buildID > 0 {
		q += ` AND build_id=?`
		args = append(args, buildID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DeployRecord{}
	for rows.Next() {
		var r model.DeployRecord
		if err := rows.Scan(&r.ID, &r.BuildID, &r.ProjectID, &r.ServerID, &r.ServerName,
			&r.ImageTag, &r.Action, &r.Status, &r.Operator, &r.Output, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) GetRecord(id int64) (*model.DeployRecord, error) {
	r := &model.DeployRecord{}
	err := s.QueryRow(`SELECT id,build_id,project_id,server_id,server_name,image_tag,
		action,status,operator,output,created_at FROM deploy_records WHERE id=?`, id).
		Scan(&r.ID, &r.BuildID, &r.ProjectID, &r.ServerID, &r.ServerName, &r.ImageTag,
			&r.Action, &r.Status, &r.Operator, &r.Output, &r.CreatedAt)
	return r, err
}

// ErrNotFound 统一错误
var ErrNotFound = errors.New("not found")

func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "not found")
}

// 确保默认管理员存在
func (s *Store) EnsureAdmin(username, passwordHash string) error {
	if s.CountUsers() > 0 {
		return nil
	}
	_, err := s.CreateUser(username, passwordHash, "admin")
	return err
}

// PrintablePath 仅用于日志
func PrintablePath(p string) string { return os.ExpandEnv(p) }
