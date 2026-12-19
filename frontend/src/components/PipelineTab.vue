<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { VueFlow, Handle, Position, MarkerType, applyNodeChanges, useVueFlow } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import '@vue-flow/controls/dist/style.css'
import { ElMessage } from 'element-plus'
import { Delete, VideoPlay, Box, Promotion, Link, Plus, Monitor } from '@element-plus/icons-vue'
import { api, newStep } from '../api'
import type { DeployServer, Pipeline, Project, Step, StepType } from '../types'

const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ (e: 'built'): void }>()
const pipelines = ref<Pipeline[]>([])
const current = ref<Pipeline | null>(null)
const draft = ref<Step[]>([])
const PIPE_NAME = '默认流水线'
const saving = ref(false)
const editIndex = ref(-1)
const editing = ref<Step | null>(null)
const addDialog = ref(false)
const canManage = computed(() => (props.project.my_permission ?? -1) >= 2)
const servers = ref<DeployServer[]>([])
const stepOptions = [
  { type: 'script' as StepType, title: '执行脚本', desc: '在源码目录执行 Shell 命令，如 npm install、go test', icon: VideoPlay, cls: 'script' },
  { type: 'docker_build' as StepType, title: '构建 Docker 镜像', desc: 'docker build 并打上版本 tag，需先配置项目镜像名称', icon: Box, cls: 'docker' },
  { type: 'deploy' as StepType, title: '部署到服务器', desc: '通过 SSH 分发镜像并重启容器，自动保留 7 个历史版本', icon: Promotion, cls: 'deploy' },
  { type: 'http_request' as StepType, title: '网络请求', desc: '调用自定义 HTTP 接口，可用于通知、审批或触发外部系统', icon: Link, cls: 'http' },
  { type: 'remote_shell' as StepType, title: '远程 Shell', desc: '在部署服务器上执行 Shell 命令，可用变量和 SSH 配置', icon: Monitor, cls: 'remote' },
]

async function loadServers() {
  try { servers.value = await api.servers.list(props.project.id) }
  catch { servers.value = [] }
}

const flowNodes = ref<any[]>([])
const flowEdges = ref<any[]>([])
const { fitView } = useVueFlow()

async function load(keepId?: number) {
  pipelines.value = await api.pipelines.list(props.project.id)
  if (keepId) current.value = pipelines.value.find(x => x.id === keepId) || pipelines.value[0] || null
  else current.value = pipelines.value[0] || null
  resetDraft()
}
function resetDraft() {
  draft.value = current.value ? JSON.parse(JSON.stringify(current.value.steps)) : []
}
async function create() {
  const p = await api.pipelines.save({ project_id: props.project.id, name: PIPE_NAME, steps: [] })
  ElMessage.success('流水线已创建'); await load(p.id)
}
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(current.value?.steps || []))

async function save() {
  saving.value = true
  try {
    const p = await api.pipelines.save({ id: current.value?.id, project_id: props.project.id, name: PIPE_NAME, steps: draft.value })
    ElMessage.success('流水线已保存'); await load(p.id)
  } catch (e: any) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function build() {
  if (!current.value) { ElMessage.warning('请先创建并保存流水线'); return }
  try {
    await api.builds.trigger(props.project.id, current.value.id)
    ElMessage.success('已触发构建'); emit('built')
  } catch (e: any) { ElMessage.error(e.message) }
}

function openAdd() { addDialog.value = true }
function addStep(type: StepType) {
  draft.value.push(newStep(type))
  addDialog.value = false
  editStep(draft.value.length - 1)
}
function editStep(i: number) {
  editIndex.value = i
  editing.value = JSON.parse(JSON.stringify(draft.value[i]))
}
function confirmStep() {
  if (!editing.value) return
  if (!editing.value.name.trim()) { ElMessage.warning('步骤名称不能为空'); return }
  if (editing.value.type === 'http_request') {
    const url = (editing.value.url || '').trim()
    if (!url) { ElMessage.warning('请填写请求地址'); return }
    if (!/^https?:\/\//.test(url)) { ElMessage.warning('请求地址必须以 http:// 或 https:// 开头'); return }
    editing.value.url = url
    editing.value.method = editing.value.method || 'GET'
    editing.value.timeout = editing.value.timeout || 30
    editing.value.expect_status = editing.value.expect_status || 0
  }
  if (editing.value.type === 'remote_shell') {
    if (!(editing.value.command || '').trim()) { ElMessage.warning('请填写远程 Shell 指令'); return }
    editing.value.timeout = editing.value.timeout || 30
  }
  draft.value[editIndex.value] = editing.value
  editing.value = null
}
function removeStep(i: number) { draft.value.splice(i, 1) }
function typeInfo(t: StepType) {
  return { script: ['脚本', '#2563eb'], docker_build: ['Docker 构建', '#7c3aed'], deploy: ['部署', '#0891b2'], http_request: ['网络请求', '#059669'], remote_shell: ['远程 Shell', '#ea580c'] }[t]
}
function desc(s: Step) {
  if (s.type === 'script') return s.command || '（未配置指令）'
  if (s.type === 'docker_build') return `Dockerfile: ${s.dockerfile || 'Dockerfile'}\n上下文: ${s.context || '.'}`
  if (s.type === 'http_request') return `${s.method || 'GET'} ${s.url || '（未配置地址）'}\n期望状态: ${s.expect_status || '2xx'}`
  if (s.type === 'remote_shell') {
    const ids = s.server_ids || []
    const target = ids.length ? `${ids.length} 台指定服务器` : '所有启用服务器'
    return `${s.command || '（未配置指令）'}\n目标: ${target}`
  }
  const ids = s.server_ids || []
  if (!ids.length) return `部署镜像到该项目所有启用的服务器，保留最近 7 个历史版本`
  const names = ids.map(id => servers.value.find(x => x.id === id)?.name || ('#' + id)).join('、')
  return `部署镜像到：${names}\n保留最近 7 个历史版本`
}

// ---------- Vue Flow ----------
function rebuildFlow() {
  const gap = 236
  const y = 60
  const nodes: any[] = [{
    id: 'checkout', type: 'step', position: { x: 40, y }, draggable: false,
    data: { kind: 'checkout', tag: '自动步骤', color: '#64748b', name: '拉取源码',
      desc: `从 Git 克隆 ${props.project.branch} 分支，读取 commit 并生成镜像 tag` },
  }]
  draft.value.forEach((s, i) => nodes.push({
    id: 'step-' + s.id, type: 'step', position: { x: 40 + (i + 1) * gap, y },
    draggable: canManage.value,
    data: { kind: 'step', index: i, tag: typeInfo(s.type)[0], color: typeInfo(s.type)[1], name: s.name, desc: desc(s), stepType: s.type },
  }))
  if (canManage.value) nodes.push({
    id: 'add', type: 'step', position: { x: 40 + (draft.value.length + 1) * gap, y }, draggable: false,
    data: { kind: 'add', tag: '', color: '', name: '添加步骤', desc: '' },
  })
  flowNodes.value = nodes
  const ids = nodes.map(n => n.id)
  flowEdges.value = ids.slice(0, -1).map((id, i) => ({
    id: 'e-' + i, type: 'default', source: id, target: ids[i + 1], animated: true,
    style: { stroke: '#94a3b8', strokeWidth: 2 },
    markerEnd: { type: MarkerType.ArrowClosed, color: '#94a3b8' },
  }))
  nextTick(() => { try { fitView({ padding: 0.18, duration: 250, maxZoom: 1.1 }) } catch { /* 首次渲染忽略 */ } })
}
function onNodesChange(changes: any[]) { flowNodes.value = applyNodeChanges(changes, flowNodes.value) }
// 拖动结束后按落点 x 坐标重排步骤，随后重新对齐为线性流水线
function onNodeDragStop({ node }: any) {
  if (node?.data?.kind !== 'step' || !canManage.value) return
  const oldIndex = node.data.index as number
  const steps = flowNodes.value.filter(n => n.data?.kind === 'step')
  // node 是事件携带的实时节点，其它节点取受控数组里的最新位置
  const draggedX = node.position?.x ?? 0
  let newIndex = 0
  for (const n of steps) {
    if (n.id === node.id) continue
    if (draggedX > (n.position?.x ?? 0)) newIndex++
  }
  if (newIndex === oldIndex) { rebuildFlow(); return }
  const next = [...draft.value]
  const [item] = next.splice(oldIndex, 1)
  next.splice(newIndex, 0, item)
  draft.value = next
  rebuildFlow()
  ElMessage.success(`步骤已移动到第 ${newIndex + 1} 位`)
}
function onNodeClick({ node }: any) {
  const data = node?.data
  if (data?.kind === 'add') openAdd()
  else if (data?.kind === 'step') editStep(data.index)
}
watch([draft, canManage, () => props.project.branch], rebuildFlow, { deep: true })
onMounted(() => { loadServers(); load(); rebuildFlow() })
</script>

<template>
  <div>
    <div class="spread mb16">
      <div class="row">
        <el-button v-if="canManage && current" type="primary" plain @click="openAdd">+ 添加步骤</el-button>
        <el-tag v-if="dirty" type="warning" size="small">未保存的修改</el-tag>
      </div>
      <div class="row">
        <el-button type="primary" :disabled="!canManage || !dirty" :loading="saving" @click="save">保存流水线</el-button>
        <el-button type="success" :disabled="!canManage || !current || dirty" @click="build">▶ 手动构建</el-button>
      </div>
    </div>

    <div v-if="current" class="card">
      <div class="small muted mb8">点击节点编辑步骤，按住节点拖动可调整顺序；某一步失败后流水线立即中断，后续步骤标记为跳过。</div>

      <div class="flow-canvas">
        <VueFlow
          :nodes="flowNodes"
          :edges="flowEdges"
          :nodes-draggable="canManage"
          :nodes-connectable="false"
          :elements-selectable="false"
          :zoom-on-double-click="false"
          :min-zoom="0.35"
          :max-zoom="1.6"
          fit-view-on-init
          @nodes-change="onNodesChange"
          @node-drag-stop="onNodeDragStop"
          @node-click="onNodeClick"
        >
          <template #node-step="{ data }">
            <div class="vf-node" :class="{ 'vf-locked': data.kind !== 'step', 'vf-add': data.kind === 'add' }">
              <Handle type="target" :position="Position.Left" v-if="data.kind !== 'checkout'" />
              <span v-if="data.tag" class="vf-tag" :style="{ background: data.color }">{{ data.tag }}</span>
              <div class="vf-title">{{ data.kind === 'checkout' ? '① ' : data.kind === 'step' ? `${data.index + 2}. ` : '' }}{{ data.name }}</div>
              <div class="vf-desc mono">{{ data.desc || (data.kind === 'add' ? '点击添加新的流水线步骤' : '') }}</div>
              <el-button
                v-if="data.kind === 'step' && canManage"
                class="vf-remove"
                circle
                size="small"
                type="danger"
                plain
                title="删除该步骤"
                @click.stop="removeStep(data.index)"
              >
                <el-icon><Delete /></el-icon>
              </el-button>
              <Handle type="source" :position="Position.Right" v-if="data.kind !== 'add'" />
            </div>
          </template>
          <Background :gap="18" :size="1" />
          <Controls />
        </VueFlow>
      </div>
    </div>
    <div v-else class="card empty-pipeline">
      <div class="empty-icon">⚙</div>
      <h3>还没有流水线</h3>
      <p class="muted">每个项目配置一条流水线，定义从源码到镜像到部署的完整步骤。</p>
      <el-button v-if="canManage" type="primary" @click="create">创建流水线</el-button>
    </div>

    <el-dialog v-model="addDialog" width="640px" class="add-step-dialog" :close-on-click-modal="false">
      <template #header>
        <div class="add-step-header">
          <div class="add-step-header-icon"><el-icon><Plus /></el-icon></div>
          <div>
            <div class="add-step-header-title">添加流水线步骤</div>
            <div class="add-step-header-sub">选择步骤类型，添加后可在流程图中拖动排序</div>
          </div>
        </div>
      </template>
      <div class="add-step-intro">
        <div class="add-step-intro-icon"><el-icon><VideoPlay /></el-icon></div>
        <div>
          <div class="add-step-intro-title">构建流程由你组合</div>
          <div class="add-step-intro-desc">每个步骤按顺序执行，上一步失败后后续步骤会自动跳过。</div>
        </div>
      </div>
      <div class="add-step-grid">
        <button
          v-for="opt in stepOptions"
          :key="opt.type"
          type="button"
          class="add-step-card"
          :class="'add-step-card--' + opt.cls"
          @click="addStep(opt.type)"
        >
          <span class="add-step-icon"><el-icon><component :is="opt.icon" /></el-icon></span>
          <span class="add-step-text">
            <span class="add-step-title">{{ opt.title }}</span>
            <span class="add-step-desc">{{ opt.desc }}</span>
          </span>
        </button>
      </div>
    </el-dialog>

    <el-dialog :model-value="editing !== null" title="编辑步骤" width="560px" @close="editing = null">
      <el-form v-if="editing" :model="editing" label-width="100px">
        <el-form-item label="步骤名称"><el-input v-model="editing.name" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="editing.type" disabled>
            <el-option label="执行脚本" value="script" />
            <el-option label="Docker 构建" value="docker_build" />
            <el-option label="部署" value="deploy" />
            <el-option label="网络请求" value="http_request" />
            <el-option label="远程 Shell" value="remote_shell" />
          </el-select>
        </el-form-item>
        <template v-if="editing.type === 'script'">
          <el-form-item label="工作目录"><el-input v-model="editing.working_dir" placeholder="留空为源码根目录" /></el-form-item>
          <el-form-item label="操作指令">
            <el-input v-model="editing.command" type="textarea" :rows="8" placeholder="npm install&#10;npm run build" class="mono" />
            <div class="small muted mt8">支持多行，按顺序在同一个 shell 中执行；Linux/macOS 使用 bash，Windows 默认使用 cmd.exe（可通过 CICD_SHELL 覆盖）。</div>
          </el-form-item>
        </template>
        <template v-if="editing.type === 'docker_build'">
          <el-form-item label="Dockerfile"><el-input v-model="editing.dockerfile" placeholder="Dockerfile" /></el-form-item>
          <el-form-item label="构建上下文"><el-input v-model="editing.context" placeholder="." /></el-form-item>
          <div class="small muted">镜像 tag 由项目配置的镜像名称 + 构建号 + commit 自动生成。</div>
        </template>
        <template v-if="editing.type === 'http_request'">
          <el-form-item label="方法">
            <el-select v-model="editing.method" style="width:120px">
              <el-option v-for="m in ['GET','POST','PUT','PATCH','DELETE','HEAD']" :key="m" :label="m" :value="m" />
            </el-select>
          </el-form-item>
          <el-form-item label="请求地址">
            <el-input v-model="editing.url" placeholder="https://example.com/hook" />
          </el-form-item>
          <el-form-item label="请求头">
            <el-input v-model="editing.headers" type="textarea" :rows="4" placeholder="Content-Type: application/json&#10;Authorization: Bearer token" class="mono" />
            <div class="small muted mt8">每行一个，格式「Key: Value」；# 开头的行会被忽略。</div>
          </el-form-item>
          <el-form-item label="请求体">
            <el-input v-model="editing.body" type="textarea" :rows="5" placeholder='{"project":"${PROJECT_NAME}"}' class="mono" />
          </el-form-item>
          <el-form-item label="超时（秒）">
            <el-input-number v-model="editing.timeout" :min="1" :max="300" />
          </el-form-item>
          <el-form-item label="期望状态">
            <el-input-number v-model="editing.expect_status" :min="0" :max="599" />
            <div class="small muted mt8">填 0 表示接受任意 2xx 状态码。</div>
          </el-form-item>
          <el-alert type="info" :closable="false" title="支持变量：${BUILD_ID}、${BUILD_NO}、${PROJECT_ID}、${PROJECT_NAME}、${BRANCH}、${COMMIT}、${IMAGE_TAG}、${TRIGGER}、${OPERATOR}" />
        </template>
        <template v-if="editing.type === 'remote_shell'">
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
            <div class="small muted mt8">不选则在该项目所有启用的服务器上执行；勾选后只执行指定服务器。</div>
          </el-form-item>
          <el-form-item label="工作目录"><el-input v-model="editing.working_dir" placeholder="留空则使用服务器默认目录" /></el-form-item>
          <el-form-item label="Shell 指令">
            <el-input v-model="editing.command" type="textarea" :rows="8" class="mono" placeholder="echo hello&#10;systemctl restart nginx" />
          </el-form-item>
          <el-form-item label="超时（秒）">
            <el-input-number v-model="editing.timeout" :min="1" :max="300" />
          </el-form-item>
          <el-alert type="info" :closable="false" title="支持构建变量：${BUILD_ID}、${BUILD_NO}、${PROJECT_ID}、${PROJECT_NAME}、${BRANCH}、${COMMIT}、${IMAGE_TAG}、${TRIGGER}、${OPERATOR}" />
        </template>
        <template v-if="editing.type === 'deploy'">
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
            <div class="small muted mt8">不选则部署到项目下所有启用的服务器；勾选后只部署到指定服务器。</div>
          </el-form-item>
          <el-alert type="info" :closable="false" title="镜像会分发到所选服务器，保留最近 7 个版本，可在「历史版本 / 回滚」中快速回退。" />
        </template>
      </el-form>
      <template #footer><el-button @click="editing = null">取消</el-button><el-button type="primary" @click="confirmStep">确定</el-button></template>
    </el-dialog>
  </div>
</template>

<style scoped>
.empty-pipeline { text-align: center; padding: 50px 20px; }
.empty-icon { font-size: 44px; color: var(--brand); margin-bottom: 8px; }
.empty-pipeline h3 { margin: 0 0 6px; font-size: 17px; }
.empty-pipeline p { margin: 0 0 18px; font-size: 13px; }
.flow-canvas { height: 320px; border: 1px solid var(--border); border-radius: 10px; background: #fbfcfe; overflow: hidden; }
.vf-node { width: 206px; min-height: 128px; background: #fff; border: 1px solid var(--border); border-radius: 10px;
  padding: 12px; cursor: pointer; box-shadow: 0 2px 8px rgba(15,23,42,.06); transition: .15s; position: relative; }
.vf-node:hover { border-color: var(--brand); box-shadow: 0 6px 18px rgba(37,99,235,.16); transform: translateY(-2px); }
.vf-node.vf-locked { background: #f8fafc; cursor: default; }
.vf-node.vf-add { border-style: dashed; display: flex; flex-direction: column; align-items: center; justify-content: center;
  text-align: center; color: var(--muted); }
.vf-tag { font-size: 11px; color: #fff; border-radius: 4px; padding: 2px 7px; display: inline-block; margin-bottom: 8px; }
.vf-title { font-weight: 650; font-size: 14px; margin-bottom: 6px; }
.vf-desc { font-size: 12px; color: var(--muted); line-height: 1.5; max-height: 48px; overflow: hidden; white-space: pre-wrap; }
.vf-remove { position: absolute; top: 7px; right: 7px; width: 22px; height: 22px; margin: 0; padding: 0;
  opacity: 0; transition: opacity .15s; z-index: 2; }
.vf-node:hover .vf-remove { opacity: 1; }
.add-step-header { display: flex; align-items: center; gap: 12px; }
.add-step-header-icon { width: 36px; height: 36px; border-radius: 10px; background: linear-gradient(135deg, #3b82f6, #2563eb); color: #fff; display: flex; align-items: center; justify-content: center; font-size: 18px; }
.add-step-header-title { font-size: 18px; font-weight: 700; color: #0f172a; }
.add-step-header-sub { font-size: 12px; color: var(--muted); margin-top: 2px; }
.add-step-intro { display: flex; align-items: center; gap: 12px; padding: 14px 16px; border-radius: 12px;
  background: linear-gradient(135deg, #eff6ff, #f5f3ff); margin-bottom: 16px; }
.add-step-intro-icon { width: 36px; height: 36px; flex: 0 0 36px; border-radius: 10px; background: #fff; color: var(--brand);
  display: flex; align-items: center; justify-content: center; font-size: 18px; box-shadow: 0 2px 8px rgba(37,99,235,.12); }
.add-step-intro-title { font-size: 14px; font-weight: 700; color: #0f172a; }
.add-step-intro-desc { font-size: 12px; color: var(--muted); margin-top: 3px; line-height: 1.5; }
.add-step-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.add-step-card { position: relative; display: flex; align-items: flex-start; gap: 12px; width: 100%; padding: 16px;
  border: 1px solid var(--border); border-radius: 12px; background: #fff; text-align: left; cursor: pointer;
  transition: transform .15s, border-color .15s, box-shadow .15s; }
.add-step-card::after { content: '›'; position: absolute; right: 14px; top: 50%; transform: translateY(-50%); color: #94a3b8; font-size: 22px; line-height: 1; }
.add-step-card:hover { transform: translateY(-2px); border-color: var(--brand); box-shadow: 0 8px 20px rgba(37,99,235,.12); }
.add-step-card:last-child:nth-child(odd) { grid-column: 1 / -1; }
.add-step-card:hover::after { color: var(--brand); }
.add-step-icon { width: 38px; height: 38px; flex: 0 0 38px; border-radius: 10px; color: #fff; display: flex; align-items: center; justify-content: center; font-size: 18px; }
.add-step-card--script .add-step-icon { background: linear-gradient(135deg, #60a5fa, #2563eb); }
.add-step-card--docker .add-step-icon { background: linear-gradient(135deg, #a78bfa, #7c3aed); }
.add-step-card--deploy .add-step-icon { background: linear-gradient(135deg, #22d3ee, #0891b2); }
.add-step-card--http .add-step-icon { background: linear-gradient(135deg, #34d399, #059669); }
.add-step-card--remote .add-step-icon { background: linear-gradient(135deg, #fb923c, #ea580c); }
.add-step-text { display: flex; flex-direction: column; gap: 5px; min-width: 0; padding-right: 16px; }
.add-step-title { font-size: 14px; font-weight: 700; color: #0f172a; }
.add-step-desc { font-size: 12px; line-height: 1.5; color: var(--muted); }
:deep(.add-step-dialog .el-dialog__header) { border-bottom: 1px solid var(--border); padding: 18px 24px; margin-right: 0; }
:deep(.add-step-dialog .el-dialog__body) { padding: 20px 24px 24px; }
:deep(.add-step-dialog .el-dialog__headerbtn) { top: 18px; right: 20px; }
@media (max-width: 640px) { .add-step-grid { grid-template-columns: 1fr; } }
:deep(.vue-flow__node) { cursor: default; }
:deep(.vue-flow__controls-button) { background: #fff; border-bottom: 1px solid var(--border); }
</style>
