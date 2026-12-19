import type {
  ApiResp, Build,   DeployRecord, DeployServer, Member, Pipeline,
  Project, SSHKey, Step, User, WorkspaceStats, CleanupResult, BuildVariable,
} from './types'

const TOKEN_KEY = 'cicd_token'

export function getToken() { return localStorage.getItem(TOKEN_KEY) || '' }
export function setToken(t: string) { localStorage.setItem(TOKEN_KEY, t) }
export function clearToken() { localStorage.removeItem(TOKEN_KEY) }

async function request<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers = new Headers(opts.headers)
  if (!(opts.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) headers.set('Authorization', 'Bearer ' + token)
  const res = await fetch(path, { ...opts, headers })
  let data: ApiResp<T>
  try { data = await res.json() } catch { throw new Error('服务响应异常') }
  if (!res.ok || data.code !== 0) throw new Error(data.message || `请求失败 (${res.status})`)
  return data.data
}

const get = <T>(p: string) => request<T>(p)
const post = <T>(p: string, body?: unknown) => request<T>(p, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
const put = <T>(p: string, body: unknown) => request<T>(p, { method: 'PUT', body: JSON.stringify(body) })
const del = <T>(p: string) => request<T>(p, { method: 'DELETE' })

export const api = {
  login: (username: string, password: string) => post<{ token: string; user: User }>('/api/auth/login', { username, password }),
  me: () => get<User>('/api/auth/me'),

  users: {
    simple: () => get<Pick<User, 'id' | 'username' | 'role'>[]>('/api/users/simple'),
    list: () => get<User[]>('/api/users'),
    create: (username: string, password: string, role: string) => post<User>('/api/users', { username, password, role }),
    update: (id: number, data: { username?: string; password?: string; old_password?: string }) => put<User>(`/api/users/${id}`, data),
    remove: (id: number) => del(`/api/users/${id}`),
    role: (id: number, role: string) => put(`/api/users/${id}/role`, { role }),
  },

  keys: {
    list: () => get<SSHKey[]>('/api/keys'),
    create: (k: Pick<SSHKey, 'name' | 'private_key' | 'public_key'>) => post<SSHKey>('/api/keys', k),
    generate: (name: string) => post<SSHKey>('/api/keys/generate', { name }),
    rename: (id: number, name: string) => put<SSHKey>(`/api/keys/${id}`, { name }),
    remove: (id: number) => del(`/api/keys/${id}`),
  },

  projects: {
    list: () => get<Project[]>('/api/projects'),
    get: (id: number) => get<Project>(`/api/projects/${id}`),
    save: (p: Partial<Project>) => p.id ? put<Project>(`/api/projects/${p.id}`, p) : post<Project>('/api/projects', p),
    remove: (id: number) => del(`/api/projects/${id}`),
    members: (id: number) => get<Member[]>(`/api/projects/${id}/members`),
    addMember: (id: number, user_id: number, permission: string) => post(`/api/projects/${id}/members`, { user_id, permission }),
    removeMember: (id: number, uid: number) => del(`/api/projects/${id}/members/${uid}`),
  },

  pipelines: {
    list: (projectId: number) => get<Pipeline[]>(`/api/projects/${projectId}/pipelines`),
    save: (p: Partial<Pipeline>) => p.id ? put<Pipeline>(`/api/pipelines/${p.id}`, p) : post<Pipeline>('/api/pipelines', p),
    remove: (id: number) => del(`/api/pipelines/${id}`),
  },

  builds: {
    list: (projectId: number) => get<Build[]>(`/api/projects/${projectId}/builds`),
    get: (id: number) => get<Build>(`/api/builds/${id}`),
    trigger: (projectId: number, pipeline_id?: number, branch?: string) => post<Build>(`/api/projects/${projectId}/builds`, { pipeline_id, branch }),
    cancel: (id: number) => post(`/api/builds/${id}/cancel`),
  },

  servers: {
    listAll: () => get<DeployServer[]>('/api/servers'),
    list: (projectId: number) => get<DeployServer[]>(`/api/projects/${projectId}/servers`),
    save: (s: Partial<DeployServer>) => s.id ? put<DeployServer>(`/api/servers/${s.id}`, s) : post<DeployServer>('/api/servers', s),
    remove: (id: number) => del(`/api/servers/${id}`),
  },

  records: {
    list: (projectId: number) => get<DeployRecord[]>(`/api/projects/${projectId}/records`),
    rollback: (id: number) => post(`/api/records/${id}/rollback`),
  },

  workspaces: {
    stats: () => get<WorkspaceStats>('/api/workspaces/stats'),
    cleanup: (keep: number) => post<CleanupResult>('/api/workspaces/cleanup', { keep }),
    clear: () => post<CleanupResult>('/api/workspaces/clear', {}),
  },

  settings: {
    get: () => get<{ max_concurrent_builds: number; keep_versions: number }>('/api/settings'),
    update: (data: { max_concurrent_builds?: number; keep_versions?: number }) => put<{ max_concurrent_builds: number; keep_versions: number }>('/api/settings', data),
  },

  buildVariables: () => get<BuildVariable[]>('/api/build-variables'),
}

export function newStep(type: Step['type']): Step {
  const base: Step = { id: Math.random().toString(36).slice(2, 10), name: '', type, command: '', working_dir: '', dockerfile: 'Dockerfile', context: '.', server_ids: [] }
  if (type === 'script') base.name = '执行脚本'
  if (type === 'docker_build') base.name = '构建 Docker 镜像'
  if (type === 'deploy') base.name = '部署到服务器'
  if (type === 'http_request') {
    base.name = '网络请求'
    base.method = 'GET'
    base.url = ''
    base.headers = ''
    base.body = ''
    base.timeout = 30
    base.expect_status = 0
  }
  if (type === 'remote_shell') {
    base.name = '远程 Shell'
    base.command = ''
    base.working_dir = ''
    base.timeout = 30
  }
  return base
}
