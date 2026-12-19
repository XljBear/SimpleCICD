<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'
import type { CleanupResult, WorkspaceStats } from '../types'

const auth = useAuth()
const stats = ref<WorkspaceStats | null>(null)
const keep = ref(5)
const loading = ref(false)
const result = ref<CleanupResult | null>(null)
const settingsSaving = ref(false)
const settings = reactive({ max_concurrent_builds: 1, keep_versions: 7 })

async function load() {
  loading.value = true
  try {
    stats.value = await api.workspaces.stats()
    if (auth.isAdmin) {
      const s = await api.settings.get()
      settings.max_concurrent_builds = s.max_concurrent_builds
      settings.keep_versions = s.keep_versions
    }
  } catch (e: any) { ElMessage.error(e.message) }
  finally { loading.value = false }
}
async function saveSettings() {
  if (settings.max_concurrent_builds < 1 || settings.max_concurrent_builds > 20) {
    ElMessage.warning('同时构建数量需在 1 到 20 之间')
    return
  }
  if (settings.keep_versions < 1 || settings.keep_versions > 50) {
    ElMessage.warning('镜像版本保留数量需在 1 到 50 之间')
    return
  }
  settingsSaving.value = true
  try {
    const updated = await api.settings.update({
      max_concurrent_builds: settings.max_concurrent_builds,
      keep_versions: settings.keep_versions,
    })
    settings.max_concurrent_builds = updated.max_concurrent_builds
    settings.keep_versions = updated.keep_versions
    ElMessage.success('已保存，设置立即生效')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { settingsSaving.value = false }
}
async function cleanup() {
  if (keep.value < 0) { ElMessage.warning('保留数量不能为负数'); return }
  await ElMessageBox.confirm(
    `将清理历史构建工作区，每个项目保留最近 ${keep.value} 次构建的源码（填 0 则不保留，全部清理）。正在运行/排队的构建不会被清理。此操作不可撤销。`,
    '确认清理', { type: 'warning', confirmButtonText: '开始清理' },
  )
  try {
    result.value = await api.workspaces.cleanup(keep.value)
    ElMessage.success(`已清理 ${result.value.removed} 个目录，释放 ${result.value.freed}`)
    load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function clearAll() {
  await ElMessageBox.confirm(
    '将清空所有历史构建工作区（正在运行/排队的构建除外），释放全部磁盘空间。此操作不可撤销。',
    '确认全部清空', { type: 'warning', confirmButtonText: '全部清空', confirmButtonClass: 'el-button--danger' },
  )
  try {
    result.value = await api.workspaces.clear()
    ElMessage.success(`已清空 ${result.value.removed} 个目录，释放 ${result.value.freed}`)
    load()
  } catch (e: any) { ElMessage.error(e.message) }
}
onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>系统维护</h1><div class="desc">清理构建过程中产生的历史源码工作区，释放磁盘空间</div></div>
    </div>

    <div class="grid" style="grid-template-columns: repeat(auto-fit, minmax(240px, 1fr))">
      <div class="card stat-card">
        <div class="stat-label">工作区目录数</div>
        <div class="stat-value">{{ stats?.total_dirs ?? '-' }}</div>
      </div>
      <div class="card stat-card">
        <div class="stat-label">磁盘占用</div>
        <div class="stat-value">{{ stats?.total_size || '-' }}</div>
      </div>
      <div class="card stat-card">
        <div class="stat-label">最早工作区</div>
        <div class="stat-value small">{{ stats?.oldest_at || '-' }}</div>
      </div>
      <div class="card stat-card">
        <div class="stat-label">最近工作区</div>
        <div class="stat-value small">{{ stats?.newest_at || '-' }}</div>
      </div>
    </div>

    <div v-if="auth.isAdmin" class="card mt16">
      <h3 style="margin:0 0 6px">系统设置</h3>
      <p class="muted small">以下设置保存后立即生效，无需重启服务。</p>
      <div class="setting-row">
        <div class="setting-info">
          <div class="setting-name">同时构建数量</div>
          <div class="setting-desc">允许同时运行的构建数量。调小后已运行的构建不受影响，排队的构建会等待空闲槽位。</div>
        </div>
        <el-input-number v-model="settings.max_concurrent_builds" :min="1" :max="20" size="small" />
      </div>
      <div class="setting-row">
        <div class="setting-info">
          <div class="setting-name">镜像版本保留数量</div>
          <div class="setting-desc">每台服务器保留的最近镜像版本数。部署新版本时自动清理超出数量的旧镜像，范围 1 到 50。</div>
        </div>
        <el-input-number v-model="settings.keep_versions" :min="1" :max="50" size="small" />
      </div>
      <div class="row mt16">
        <el-button type="primary" size="small" :loading="settingsSaving" @click="saveSettings">保存设置</el-button>
      </div>
    </div>

    <div class="card mt16">
      <h3 style="margin:0 0 6px">清理历史工作区</h3>
      <p class="muted small">构建时会把源码拉取到独立工作区，构建结束后这些目录会保留。按项目保留最近 N 次构建的工作区，更早的将被删除。</p>
      <div class="row mt16 wrap" style="gap:10px">
        <span class="small">每个项目保留最近</span>
        <el-input-number v-model="keep" :min="0" :max="100" size="small" />
        <span class="small">次构建的工作区</span>
        <el-button v-if="auth.isAdmin" type="primary" size="small" :loading="loading" @click="cleanup">立即清理</el-button>
        <el-button v-if="auth.isAdmin" type="danger" plain size="small" :loading="loading" @click="clearAll">一键全部清空</el-button>
        <el-button size="small" text @click="load">刷新统计</el-button>
      </div>
      <p class="muted small mt8">说明：项目或构建记录已不存在的「孤儿」工作区会被优先清理；正在运行/排队的构建目录始终保留。保留数填 0 表示不保留任何历史工作区。</p>
      <el-alert v-if="!auth.isAdmin" type="info" :closable="false" class="mt16" title="仅管理员可执行清理操作" />

      <div v-if="result" class="mt16">
        <el-alert type="success" :closable="false" :title="`已清理 ${result.removed} 个目录，释放 ${result.freed}`" />
        <div v-if="result.details.length" class="log-box mt8">{{ result.details.join('\n') }}</div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.stat-card { padding: 18px 20px; }
.stat-label { font-size: 12px; color: var(--muted); }
.stat-value { font-size: 26px; font-weight: 700; margin-top: 6px; }
.stat-value.small { font-size: 14px; font-weight: 500; }
.log-box { background: #111827; color: #d1d5db; border-radius: 8px; padding: 14px; font-family: ui-monospace, Menlo, Consolas, monospace;
  font-size: 12px; line-height: 1.6; white-space: pre-wrap; max-height: 240px; overflow: auto; }
.setting-row { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 14px 0; border-bottom: 1px solid var(--border); }
.setting-name { font-size: 13px; font-weight: 600; color: #374151; }
.setting-desc { font-size: 12px; color: var(--muted); margin-top: 4px; line-height: 1.5; }
</style>
