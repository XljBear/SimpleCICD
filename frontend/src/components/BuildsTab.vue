<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import type { Build, Project } from '../types'

const props = defineProps<{ project: Project }>()
const list = ref<Build[]>([])
const detail = ref<Build | null>(null)
const openSteps = ref<number[]>([])
const branch = ref('')
const picking = ref(false)
const canBuild = computed(() => (props.project.my_permission ?? -1) >= 1)
let timer: number | undefined

async function load() {
  try {
    list.value = await api.builds.list(props.project.id)
    if (!branch.value) branch.value = props.project.branch
  } catch (e: any) {
    // 轮询中的偶发失败不应中断后续刷新
    console.warn('构建列表刷新失败', e)
  }
}
async function trigger() {
  const target = branch.value || props.project.branch
  try {
    await ElMessageBox.confirm(
      `确定手动触发项目「${props.project.name}」的构建吗？\n分支：${target}\n\n注意：同一项目正在运行的构建会被立即取消。`,
      '二次确认',
      { type: 'warning', confirmButtonText: '确认构建', cancelButtonText: '再想想' },
    )
  } catch { return }
  await api.builds.trigger(props.project.id, undefined, target)
  ElMessage.success('构建已加入队列'); picking.value = false; load()
}
async function openDetail(b: Build) {
  detail.value = await api.builds.get(b.id)
  openSteps.value = detail.value.steps?.length ? [detail.value.steps[0].id] : []
  nextTick(scrollLogs)
}
async function refreshDetail() {
  if (!detail.value) return
  // 已结束的构建不再重复请求详情，但绝不能停止列表轮询（列表仍可能有新构建）
  const status = detail.value.status
  if (status !== 'running' && status !== 'queued') return
  try {
    detail.value = await api.builds.get(detail.value.id)
    nextTick(scrollLogs)
  } catch (e: any) {
    console.warn('构建详情刷新失败', e)
  }
}
function scrollLogs() {
  document.querySelectorAll('.log-box').forEach(el => { el.scrollTop = el.scrollHeight })
}
let polling = false
function startPolling() {
  stopPolling()
  timer = window.setInterval(async () => {
    // 页面不可见或上一轮未完成时跳过，避免请求堆积与竞态
    if (document.visibilityState !== 'visible' || polling) return
    polling = true
    try {
      await load()
      if (detail.value) await refreshDetail()
    } finally {
      polling = false
    }
  }, 1500)
}
function stopPolling() { if (timer) { window.clearInterval(timer); timer = undefined } }
async function cancel() {
  if (!detail.value) return
  await api.builds.cancel(detail.value.id)
  ElMessage.success('已发送取消指令'); refreshDetail(); load()
}
function statusType(s: string) { return ['success', 'failed', 'running', 'queued', 'canceled'].includes(s) ? s : 'info' }
function time(s: string) { return s || '-' }
// 把 "2006-01-02 15:04:05" 解析为时间戳（空格替换为 T 以兼容 Safari）
function ts(s: string): number {
  if (!s) return 0
  const t = new Date(s.replace(' ', 'T')).getTime()
  return Number.isFinite(t) ? t : 0
}
function fmtDur(ms: number): string {
  if (ms < 0) ms = 0
  const sec = Math.floor(ms / 1000)
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  if (h > 0) return `${h}小时${m}分${s}秒`
  if (m > 0) return `${m}分${s}秒`
  return `${s}秒`
}
function stepDur(s: { status: string; started_at: string; finished_at: string }): string {
  const start = ts(s.started_at)
  if (!start) return '-'
  const end = (s.status === 'running' || s.status === 'pending') ? Date.now() : ts(s.finished_at)
  return fmtDur((end || Date.now()) - start)
}
function buildDur(b: Build): string {
  const start = ts(b.started_at)
  if (!start) return '-'
  const running = b.status === 'running' || b.status === 'queued'
  const end = running ? Date.now() : (ts(b.finished_at) || Date.now())
  return fmtDur(end - start)
}
onMounted(() => { load(); startPolling() })
onBeforeUnmount(stopPolling)
</script>

<template>
  <div>
    <div class="spread mb16">
      <div class="muted small">构建状态与日志每 1.5 秒自动刷新；同一项目再次触发会取消旧构建，上一步失败后后续步骤将自动跳过。</div>
      <div class="row">
        <el-button :disabled="!canBuild" @click="picking = true">▶ 触发构建</el-button>
        <el-button text @click="load">刷新</el-button>
      </div>
    </div>

    <el-table :data="list" stripe size="small" @row-click="openDetail" style="cursor:pointer">
      <el-table-column label="#" width="64">
        <template #default="{ row }">{{ row.build_no || row.id }}</template>
      </el-table-column>
      <el-table-column label="状态" width="100">
        <template #default="{ row }"><span class="badge" :class="row.status">{{ row.status }}</span></template>
      </el-table-column>
      <el-table-column label="触发" width="90">
        <template #default="{ row }"><el-tag size="small" :type="row.trigger === 'webhook' ? 'warning' : 'info'">{{ row.trigger }}</el-tag></template>
      </el-table-column>
      <el-table-column label="分支 / Commit" min-width="180">
        <template #default="{ row }"><span class="mono small">{{ row.branch }} · {{ row.commit || '-' }}</span></template>
      </el-table-column>
      <el-table-column label="镜像 Tag" min-width="200">
        <template #default="{ row }"><span class="code-inline mono">{{ row.image_tag || '-' }}</span></template>
      </el-table-column>
      <el-table-column label="操作人" width="110" prop="operator" />
      <el-table-column label="总耗时" width="100">
        <template #default="{ row }"><span class="small muted">{{ buildDur(row) }}</span></template>
      </el-table-column>
      <el-table-column label="开始时间" width="170"><template #default="{ row }"><span class="small muted">{{ time(row.started_at) }}</span></template></el-table-column>
    </el-table>

    <el-dialog :model-value="!!detail" :title="detail ? `构建 #${detail.build_no || detail.id}` : ''" width="900px" @close="detail = null">
      <template v-if="detail">
        <div class="spread mb16">
          <div class="row">
            <span class="badge" :class="detail.status">{{ detail.status }}</span>
            <span class="build-total">总耗时 {{ buildDur(detail) }}</span>
          </div>
          <el-button v-if="detail.status === 'running' || detail.status === 'queued'" size="small" type="danger" plain @click="cancel">取消构建</el-button>
        </div>
        <div class="small muted mb8">触发：{{ detail.trigger }} · 分支：{{ detail.branch }} · Commit：{{ detail.commit || '-' }} · 开始：{{ time(detail.started_at) }}</div>
        <div class="small muted mb8" v-if="detail.image_tag">镜像：<code class="mono">{{ detail.image_tag }}</code></div>

        <div v-for="s in detail.steps || []" :key="s.id" class="step-row">
          <div class="head" @click="openSteps.includes(s.id) ? openSteps = openSteps.filter(x => x !== s.id) : openSteps.push(s.id)">
            <span class="dot" :class="s.status" />
            <span style="font-weight:600">{{ s.name }}</span>
            <el-tag size="small" type="info">{{ s.type }}</el-tag>
            <span class="badge" :class="s.status">{{ s.status }}</span>
            <span class="step-dur">耗时 {{ stepDur(s) }}</span>
            <span class="small muted" v-if="s.finished_at">{{ s.finished_at }}</span>
            <span style="margin-left:auto;color:#9ca3af">{{ openSteps.includes(s.id) ? '▾' : '▸' }}</span>
          </div>
          <div v-if="s.command" class="small muted mt8 mono">{{ s.command }}</div>
          <div v-if="openSteps.includes(s.id)" class="log-box mt8">{{ s.output || '（暂无输出）' }}</div>
        </div>
      </template>
    </el-dialog>

    <el-dialog v-model="picking" title="手动触发构建" width="420px">
      <el-form label-width="90px">
        <el-form-item label="构建分支"><el-input v-model="branch" placeholder="main" /></el-form-item>
      </el-form>
      <p class="small muted">流水线会从该分支拉取最新源码。</p>
      <template #footer><el-button @click="picking = false">取消</el-button><el-button type="primary" @click="trigger">开始构建</el-button></template>
    </el-dialog>
  </div>
</template>
