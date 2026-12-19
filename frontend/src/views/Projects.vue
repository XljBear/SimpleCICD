<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Link, EditPen, Delete, CircleCheck, Remove } from '@element-plus/icons-vue'
import { api } from '../api'
import { useAuth } from '../stores'
import type { Project, SSHKey } from '../types'

const auth = useAuth()
const router = useRouter()
const list = ref<Project[]>([])
const keys = ref<SSHKey[]>([])
const loading = ref(false)
const dialog = ref(false)
const editing = ref(false)
const form = reactive<Partial<Project>>({})

let loadingList = false
async function load(silent = false) {
  if (loadingList) return
  loadingList = true
  if (!silent) loading.value = true
  try {
    list.value = await api.projects.list()
    if (auth.isAdmin) keys.value = await api.keys.list()
  } catch (e: any) {
    if (!silent) ElMessage.error(e.message)
  } finally {
    loadingList = false
    if (!silent) loading.value = false
  }
}
function blankDeploy() {
  return { deploy_path: '', container_name: '', deploy_type: 'run' as const, port_mappings: [], compose_file: 'docker-compose.yml', compose_service: '' }
}
function openCreate() {
  editing.value = false
  Object.assign(form, { name: '', description: '', git_url: '', branch: 'main', ssh_key_id: undefined, dockerfile: 'Dockerfile', image_name: '', webhook_secret: '', enabled: true, ...blankDeploy() })
  dialog.value = true
}
function openEdit(p: Project) {
  editing.value = true
  Object.assign(form, { ...blankDeploy(), ...p, ssh_key_id: p.ssh_key_id || undefined })
  dialog.value = true
}
async function save() {
  if (!form.name || !form.git_url) { ElMessage.warning('请填写名称和 Git 地址'); return }
  try {
    await api.projects.save({ ...form, ssh_key_id: form.ssh_key_id || 0 })
    ElMessage.success(editing.value ? '已更新' : '项目已创建')
    dialog.value = false
    load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function toggleEnabled(p: Project) {
  try {
    await api.projects.save({ ...p, enabled: !p.enabled })
    ElMessage.success(p.enabled ? '项目已停用，Webhook / 分支监听将不再触发构建' : '项目已启用')
    load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(p: Project) {
  await ElMessageBox.confirm(`确定删除项目「${p.name}」？相关流水线、构建和记录将一并删除。`, '警告', { type: 'warning' })
  try { await api.projects.remove(p.id); ElMessage.success('已删除'); load() } catch (e: any) { ElMessage.error(e.message) }
}
function buildLabel(p: Project) {
  const map: Record<string, string> = { success: '构建成功', failed: '构建失败', running: '构建中', queued: '排队中', canceled: '已取消' }
  if (!p.last_build_status) return '暂无构建'
  return map[p.last_build_status] || p.last_build_status
}
function buildDot(p: Project) {
  const s = p.last_build_status
  return s === 'success' ? 'ok' : s === 'failed' ? 'bad' : s ? 'wait' : 'none'
}
// 每秒 tick，让「构建中」的已用时间实时跳动
const now = ref(Date.now())
let tickTimer: number | undefined
let pollTimer: number | undefined
function stopPolling() { if (pollTimer) { window.clearInterval(pollTimer); pollTimer = undefined } }
function startPolling() {
  stopPolling()
  pollTimer = window.setInterval(() => {
    if (document.visibilityState !== 'visible') return
    void load(true)
  }, 2000)
}
function parseTs(s?: string): number {
  if (!s) return 0
  const t = new Date(s.replace(' ', 'T')).getTime()
  return Number.isFinite(t) ? t : 0
}
function durText(ms: number): string {
  if (ms < 0) ms = 0
  const sec = Math.floor(ms / 1000)
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  return h > 0 ? `${h}小时${m}分${s}秒` : m > 0 ? `${m}分${s}秒` : `${s}秒`
}
function buildTime(p: Project) {
  if (p.last_build_status === 'running' || p.last_build_status === 'queued') {
    const start = parseTs(p.last_build_started_at || p.last_build_at)
    if (start) return `已构建 ${durText(now.value - start)}`
  }
  if (!p.last_build_at) return '尚无构建记录'
  return p.last_build_at
}
function shortTag(p: Project) {
  if (!p.last_image_tag) return '-'
  const i = p.last_image_tag.lastIndexOf(':')
  return i >= 0 ? p.last_image_tag.slice(i + 1) : p.last_image_tag
}
function webhookUrl(p: Project) { return location.origin + '/api/webhook/' + p.id }
async function copyWebhook(p: Project) {
  try { await navigator.clipboard.writeText(webhookUrl(p)); ElMessage.success('Webhook 地址已复制') }
  catch { ElMessage.info(webhookUrl(p)) }
}
onMounted(() => {
  load()
  tickTimer = window.setInterval(() => { now.value = Date.now() }, 1000)
  startPolling()
})
onBeforeUnmount(() => {
  if (tickTimer) window.clearInterval(tickTimer)
  stopPolling()
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>项目</h1><div class="desc">管理源码仓库、构建流水线与部署目标；构建状态每 2 秒自动刷新</div></div>
      <el-button v-if="auth.isAdmin" type="primary" @click="openCreate">+ 新建项目</el-button>
    </div>

    <div v-loading="loading" class="grid grid-2">
      <div v-for="p in list" :key="p.id" class="card project-card">
        <div class="pc-head">
          <div class="pc-icon">{{ (p.name || 'P').charAt(0).toUpperCase() }}</div>
          <div class="pc-head-main">
            <div class="pc-title" @click="router.push('/projects/' + p.id)">{{ p.name }}</div>
            <div class="pc-repo" :title="p.git_url">
              <span class="repo-dot" />{{ p.git_url }}
            </div>
          </div>
          <div class="pc-head-tags">
            <span class="pc-state" :class="p.enabled ? 'on' : 'off'">{{ p.enabled ? '启用' : '已停用' }}</span>
            <span class="pc-branch">{{ p.branch }}</span>
          </div>
        </div>

        <div class="pc-desc">{{ p.description || '暂无项目描述' }}</div>

        <div class="pc-build" @click="p.last_build_id && router.push('/projects/' + p.id + '?tab=builds')">
          <span class="build-dot" :class="buildDot(p)" />
          <span class="build-label">{{ buildLabel(p) }}</span>
          <span v-if="p.last_build_id" class="build-id">#{{ p.last_build_no || p.last_build_id }}</span>
          <span class="build-time">{{ buildTime(p) }}</span>
        </div>

        <div class="pc-stats">
          <div class="pc-stat">
            <span class="stat-num">{{ p.build_count ?? 0 }}</span>
            <span class="stat-label">累计构建</span>
          </div>
          <div class="pc-stat" :title="p.last_image_tag || '尚无构建'">
            <span class="stat-num mono">{{ shortTag(p) }}</span>
            <span class="stat-label">最近版本</span>
          </div>
          <div class="pc-stat" :title="p.last_commit || '尚无构建'">
            <span class="stat-num mono">{{ p.last_commit || '-' }}</span>
            <span class="stat-label">最近提交</span>
          </div>
        </div>

        <div class="pc-footer">
          <el-button type="primary" size="small" @click="router.push('/projects/' + p.id)">进入项目 →</el-button>
          <div class="row" style="gap:2px">
            <el-tooltip content="复制 Webhook 地址" placement="top">
              <el-button size="small" text circle @click="copyWebhook(p)"><el-icon><Link /></el-icon></el-button>
            </el-tooltip>
            <template v-if="auth.isAdmin">
              <el-tooltip :content="p.enabled ? '停用项目（禁止 Webhook 触发）' : '启用项目'" placement="top">
                <el-button size="small" text circle :type="p.enabled ? 'warning' : 'success'" @click="toggleEnabled(p)">
                  <el-icon><CircleCheck v-if="!p.enabled" /><Remove v-else /></el-icon>
                </el-button>
              </el-tooltip>
              <el-tooltip content="编辑项目" placement="top">
                <el-button size="small" text circle @click="openEdit(p)"><el-icon><EditPen /></el-icon></el-button>
              </el-tooltip>
              <el-button size="small" text circle type="danger" title="删除项目" @click="remove(p)"><el-icon><Delete /></el-icon></el-button>
            </template>
          </div>
        </div>
      </div>
      <div v-if="!loading && list.length === 0" class="card empty">
        <div style="font-size:40px">📦</div>
        <h3>还没有项目</h3>
        <p class="muted">{{ auth.isAdmin ? '点击右上角「新建项目」开始' : '管理员尚未给你分配项目权限' }}</p>
      </div>
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑项目' : '新建项目'" width="640px">
      <el-form :model="form" label-width="132px">
        <el-form-item label="项目名称" required><el-input v-model="form.name" placeholder="例如：order-service" /></el-form-item>
        <el-form-item label="启用项目">
          <el-switch v-model="form.enabled" />
          <span class="small muted" style="margin-left:10px">停用后 Webhook / 分支监听不会再自动触发构建</span>
        </el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" :rows="2" /></el-form-item>
        <el-form-item label="Git 地址" required>
          <el-input v-model="form.git_url" placeholder="git@github.com:org/repo.git 或 https://..." />
          <div class="small muted mt8">使用 SSH 地址时请在下方选择私钥；HTTPS 私有仓库需在地址中携带凭据。</div>
        </el-form-item>
        <el-form-item label="监听分支"><el-input v-model="form.branch" placeholder="main" /></el-form-item>
        <el-form-item label="SSH 私钥">
          <el-select v-model="form.ssh_key_id" clearable placeholder="不使用私钥" style="width:100%">
            <el-option v-for="k in keys" :key="k.id" :label="k.name + ' (#' + k.id + ')'" :value="k.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="Dockerfile"><el-input v-model="form.dockerfile" placeholder="Dockerfile" /></el-form-item>
        <el-form-item label="镜像名称">
          <el-input v-model="form.image_name" placeholder="留空则使用项目名" />
          <div class="small muted mt8">最终 tag 形如 <code>imageName:b{构建号}-{commit}</code></div>
        </el-form-item>
        <el-form-item label="Webhook Secret">
          <el-input v-model="form.webhook_secret" placeholder="留空自动生成" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.project-card { padding: 20px 22px 16px; transition: box-shadow .18s, transform .18s; display: flex; flex-direction: column; }
.project-card:hover { box-shadow: 0 8px 28px rgba(15, 23, 42, .08); transform: translateY(-2px); }

.pc-head { display: flex; align-items: flex-start; gap: 12px; }
.pc-icon { width: 42px; height: 42px; flex: 0 0 42px; border-radius: 11px; display: flex; align-items: center; justify-content: center;
  font-size: 18px; font-weight: 800; color: #fff; background: linear-gradient(135deg, #3b82f6, #6366f1); box-shadow: 0 4px 10px rgba(59,130,246,.28); }
.pc-head-main { min-width: 0; flex: 1; }
.pc-title { font-size: 17px; font-weight: 700; color: var(--text); cursor: pointer; line-height: 1.4; }
.pc-title:hover { color: var(--brand); }
.pc-repo { margin-top: 3px; font-size: 12px; color: var(--muted); font-family: ui-monospace, Menlo, Consolas, monospace;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.repo-dot { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: #10b981; margin-right: 6px; vertical-align: middle; }
.pc-head-tags { flex: 0 0 auto; display: flex; flex-direction: column; align-items: flex-end; gap: 5px; }
.pc-state { padding: 2px 8px; border-radius: 20px; font-size: 11px; font-weight: 600; }
.pc-state.on { background: #e8f8ee; color: #1a7f37; }
.pc-state.off { background: #f4f4f5; color: #909399; }
.pc-branch { padding: 3px 9px; border-radius: 6px; background: #f1f5f9; color: #475569; font-size: 12px; font-family: ui-monospace, Menlo, Consolas, monospace; }

.pc-desc { margin: 16px 0 18px; font-size: 13px; color: var(--muted); line-height: 1.6; min-height: 40px;
  display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }

.pc-build { display: flex; align-items: center; gap: 7px; margin: -6px 0 16px; padding: 8px 12px; border-radius: 8px;
  background: #f8fafc; font-size: 12px; cursor: pointer; transition: background .15s; }
.pc-build:hover { background: #eef2ff; }
.build-dot { width: 8px; height: 8px; border-radius: 50%; flex: 0 0 8px; }
.build-dot.ok { background: #18a058; } .build-dot.bad { background: #d03050; }
.build-dot.wait { background: #2080f0; animation: blink 1s infinite; } .build-dot.none { background: #cbd5e1; }
@keyframes blink { 50% { opacity: .35; } }
.build-label { font-weight: 600; color: var(--text); }
.build-id { color: var(--muted); font-family: ui-monospace, Menlo, Consolas, monospace; }
.build-time { margin-left: auto; color: var(--muted); font-size: 11px; }
.pc-stats { display: flex; gap: 0; border-top: 1px solid var(--border); border-bottom: 1px solid var(--border); padding: 14px 0; }
.pc-stat { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; text-align: center; min-width: 0; }
.pc-stat + .pc-stat { border-left: 1px solid var(--border); }
.stat-num { font-size: 15px; font-weight: 700; color: var(--text); line-height: 1.2; width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.stat-label { font-size: 11px; color: var(--muted); }

.pc-footer { display: flex; align-items: center; justify-content: space-between; margin-top: 14px; }
.empty { text-align: center; padding: 60px 20px; grid-column: 1 / -1; }
</style>
