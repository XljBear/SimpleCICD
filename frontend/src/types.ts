export interface User {
  id: number
  username: string
  role: 'admin' | 'developer'
  created_at: string
  two_factor_enabled?: boolean
}

export interface LoginResult {
  token: string
  user: User
  two_factor_required?: boolean
}

export interface TwoFAStatus {
  enabled: boolean
  recovery_left: number
}

export interface TwoFASetup {
  secret: string
  uri: string
}

export interface SSHKey {
  id: number
  name: string
  private_key: string
  public_key: string
  created_at: string
}

export interface Registry {
  id: number
  name: string
  address: string
  username: string
  password?: string
  namespace: string
  enabled: boolean
  created_at: string
}

export interface ProjectVariable {
  id: number
  project_id: number
  name: string
  value: string
  created_at: string
}

export interface Project {
  id: number
  name: string
  description: string
  git_url: string
  branch: string
  ssh_key_id: number
  webhook_secret: string
  dockerfile: string
  image_name: string
  created_by: number
  created_at: string
  enabled: boolean
  // 项目级部署配置
  deploy_path: string
  container_name: string
  deploy_type: 'run' | 'compose'
  port_mappings: PortMapping[]
  compose_file: string
  compose_service: string
  pipeline_count?: number
  member_count?: number
  build_count?: number
  last_build_id?: number
  last_build_no?: number
  last_build_status?: string
  last_build_at?: string
  last_build_started_at?: string
  last_commit?: string
  last_image_tag?: string
  my_permission?: number
}

export interface Member {
  id: number
  project_id: number
  user_id: number
  username: string
  permission: 'view' | 'build' | 'manage'
}

export type StepType = 'script' | 'docker_build' | 'deploy' | 'http_request' | 'remote_shell' | 'registry_push' | 'zip_archive' | 'transfer_files'

export interface Step {
  id: string
  name: string
  type: StepType
  command: string
  working_dir: string
  dockerfile: string
  context: string
  server_ids?: number[]
  method?: string
  url?: string
  headers?: string
  body?: string
  timeout?: number
  expect_status?: number
  // registry_push
  registry_id?: number
  source_image?: string
  target_image?: string
  target_tag?: string
  // deploy 镜像来源
  image_source?: 'local' | 'registry'
  // zip_archive / transfer_files：构建目录下的相对路径
  source_path?: string
  archive_path?: string
  remote_path?: string
}

export interface Pipeline {
  id: number
  project_id: number
  name: string
  steps: Step[]
  failure_steps?: Step[]
  created_at: string
  updated_at: string
}

export interface BuildStep {
  id: number
  step_id: string
  name: string
  type: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'skipped'
  command: string
  output: string
  started_at: string
  finished_at: string
}

export interface Build {
  id: number
  build_no?: number
  project_id: number
  pipeline_id: number
  pipeline_name: string
  project_name?: string
  trigger: 'manual' | 'webhook'
  branch: string
  commit: string
  status: 'queued' | 'running' | 'success' | 'failed' | 'canceled'
  image_tag: string
  operator: string
  started_at: string
  finished_at: string
  steps?: BuildStep[]
}

export interface PortMapping {
  host_port: number
  container_port: number
  protocol?: string
}
export interface DeployServer {
  id: number
  project_id: number
  project_ids: number[]
  name: string
  host: string
  port: number
  user: string
  auth_type: 'key' | 'password'
  ssh_key_id: number
  password?: string
  enabled: boolean
}

export interface DeployRecord {
  id: number
  build_id: number
  project_id: number
  server_id: number
  server_name: string
  image_tag: string
  action: 'deploy' | 'rollback'
  status: 'success' | 'failed'
  operator: string
  output: string
  created_at: string
}

export interface WorkspaceStats {
  total_dirs: number
  total_bytes: number
  total_size: string
  oldest_at: string
  newest_at: string
}
export interface CleanupResult {
  removed: number
  freed_bytes: number
  freed: string
  details: string[]
}

export interface DockerUsageType {
  type: string
  total_count: number
  active_count: number
  size_bytes: number
  size: string
  reclaimable_bytes: number
  reclaimable_size: string
}
export interface DockerStats {
  available: boolean
  error?: string
  items: DockerUsageType[]
  total_bytes: number
  total_size: string
  reclaimable_bytes: number
  reclaimable_size: string
}

export interface ProjectImage {
  repository: string
  tag: string
  full_ref: string
  image_id: string
  build_id: number
  commit: string
  size_bytes: number
  size: string
  created_at: string
  dangling: boolean
}
export interface ProjectImageStats {
  available: boolean
  error?: string
  image_name: string
  images: ProjectImage[]
  total_bytes: number
  total_size: string
}
export interface ProjectImageCleanResult {
  removed: string[]
  freed_bytes: number
  freed: string
  kept: number
  error?: string
}

export interface BuildVariable {
  name: string
  description: string
  example: string
}

export interface ApiResp<T> {
  code: number
  message: string
  data: T
}
