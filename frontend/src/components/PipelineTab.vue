<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { VueFlow, Handle, Position, MarkerType, applyNodeChanges, useVueFlow } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import '@vue-flow/controls/dist/style.css'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, VideoPlay, Box, Promotion, Link, Plus, Monitor, Document, Upload, Folder, Files } from '@element-plus/icons-vue'
import { api, newStep } from '../api'
import type { BuildVariable, DeployServer, Pipeline, Project, ProjectVariable, Registry, Step, StepType } from '../types'

const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ (e: 'built'): void }>()
const pipelines = ref<Pipeline[]>([])
const current = ref<Pipeline | null>(null)
const draft = ref<Step[]>([])
const failureDraft = ref<Step[]>([])
const PIPE_NAME = '默认流水线'
const saving = ref(false)
const editIndex = ref(-1)
const editFailureIndex = ref(-1)
const addToFailure = ref(false)
const editing = ref<Step | null>(null)
const addDialog = ref(false)
const canManage = computed(() => (props.project.my_permission ?? -1) >= 2)
// 构建权限（≥1）：可构建用户也能手动触发，与构建记录页保持一致
const canBuild = computed(() => (props.project.my_permission ?? -1) >= 1)
const servers = ref<DeployServer[]>([])
const registries = ref<Registry[]>([])

async function loadRegistries() {
  try { registries.value = (await api.registries.list()).filter(r => r.enabled) }
  catch { registries.value = [] }
}

// 构建变量查看
const varsDialog = ref(false)
const buildVariables = ref<BuildVariable[]>([])
const projectVars = ref<ProjectVariable[]>([])
const varsLoading = ref(false)
async function openVariables() {
  varsDialog.value = true
  if (buildVariables.value.length && projectVars.value.length) return
  varsLoading.value = true
  try {
    const [builtin, custom] = await Promise.all([api.buildVariables(), api.projects.variables(props.project.id)])
    buildVariables.value = builtin
    projectVars.value = custom
  } catch (e: any) { ElMessage.error(e.message) }
  finally { varsLoading.value = false }
}
async function copyVariable(name: string) {
  const text = '${' + name + '}'
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制 ' + text)
  } catch {
    ElMessage.info('请手动复制：' + text)
  }
}
const stepOptions = [
  { type: 'script' as StepType, title: '执行脚本', desc: '在源码目录执行 Shell 命令，如 npm install、go test', icon: VideoPlay, cls: 'script' },
  { type: 'docker_build' as StepType, title: '构建 Docker 镜像', desc: 'docker build 并打上版本 tag，需先配置项目镜像名称', icon: Box, cls: 'docker' },
  { type: 'deploy' as StepType, title: '部署到服务器', desc: '通过 SSH 分发镜像并重启容器，自动保留最近的历史版本', icon: Promotion, cls: 'deploy' },
  { type: 'registry_push' as StepType, title: '推送镜像到仓库', desc: 'docker tag + push，将镜像推送到 Docker Registry', icon: Upload, cls: 'registry' },
  { type: 'http_request' as StepType, title: '网络请求', desc: '调用自定义 HTTP 接口，可用于通知、审批或触发外部系统', icon: Link, cls: 'http' },
  { type: 'remote_shell' as StepType, title: '远程 Shell', desc: '在部署服务器上执行 Shell 命令，可用变量和 SSH 配置', icon: Monitor, cls: 'remote' },
  { type: 'zip_archive' as StepType, title: '打包为 ZIP', desc: '将构建目录下的文件夹打包为 zip，可选上传到远程服务器解压', icon: Folder, cls: 'zip' },
  { type: 'transfer_files' as StepType, title: '传输文件到服务器', desc: '把构建目录下的文件或文件夹发送到远程服务器指定目录', icon: Files, cls: 'transfer' },
]

async function loadServers() {
  try { servers.value = await api.servers.list(props.project.id) }
  catch { servers.value = [] }
}

const flowNodes = ref<any[]>([])
const flowEdges = ref<any[]>([])
const failureFlowNodes = ref<any[]>([])
const failureFlowEdges = ref<any[]>([])
// 两个画布必须使用各自独立的 store，否则共用默认 store 会导致节点互相覆盖
const MAIN_FLOW_ID = 'pipeline-main-flow'
const FAILURE_FLOW_ID = 'pipeline-failure-flow'
const { fitView: fitMain } = useVueFlow(MAIN_FLOW_ID)
const { fitView: fitFailure } = useVueFlow(FAILURE_FLOW_ID)

async function load(keepId?: number) {
  let list = await api.pipelines.list(props.project.id)
  // 兼容历史项目：没有流水线时自动创建一条，避免用户还需手动点「创建流水线」
  if (list.length === 0 && canManage.value) {
    const created = await api.pipelines.save({ project_id: props.project.id, name: PIPE_NAME, steps: [] })
    list = await api.pipelines.list(props.project.id)
    if (!list.length) list = [created]
  }
  // 旧数据里未选择仓库时可能保存为 0，会导致下拉框显示「0」而不是占位文字
  pipelines.value = list.map(p => ({
    ...p,
    steps: (p.steps || []).map(s => ({ ...s, registry_id: s.registry_id || undefined })),
    failure_steps: (p.failure_steps || []).map(s => ({ ...s, registry_id: s.registry_id || undefined })),
  }))
  if (keepId) current.value = pipelines.value.find(x => x.id === keepId) || pipelines.value[0] || null
  else current.value = pipelines.value[0] || null
  resetDraft()
}
function resetDraft() {
  draft.value = current.value ? JSON.parse(JSON.stringify(current.value.steps)) : []
  failureDraft.value = current.value ? JSON.parse(JSON.stringify(current.value.failure_steps || [])) : []
}
const dirty = computed(() =>
  JSON.stringify(draft.value) !== JSON.stringify(current.value?.steps || []) ||
  JSON.stringify(failureDraft.value) !== JSON.stringify(current.value?.failure_steps || []),
)

async function save() {
  saving.value = true
  try {
    const p = await api.pipelines.save({
      id: current.value?.id, project_id: props.project.id, name: PIPE_NAME,
      steps: draft.value, failure_steps: failureDraft.value,
    })
    ElMessage.success('流水线已保存'); await load(p.id)
  } catch (e: any) { ElMessage.error(e.message) } finally { saving.value = false }
}
async function build() {
  if (!current.value) { ElMessage.warning('项目暂无可用流水线，请联系项目管理员配置'); return }
  try {
    await ElMessageBox.confirm(
      `确定要为项目「${props.project.name}」发起手动构建吗？当前正在运行的构建会被取消。`,
      '发起手动构建',
      { type: 'info', confirmButtonText: '开始构建', cancelButtonText: '取消' },
    )
  } catch { return }
  try {
    await api.builds.trigger(props.project.id, undefined, props.project.branch)
    ElMessage.success('构建已加入队列'); emit('built')
  } catch (e: any) { ElMessage.error(e.message) }
}

function openAdd(toFailure = false) { addToFailure.value = toFailure; addDialog.value = true }
function addStep(type: StepType) {
  const target = addToFailure.value ? failureDraft.value : draft.value
  target.push(newStep(type))
  const index = target.length - 1
  addDialog.value = false
  editStep(index, addToFailure.value)
}
function isBuildRelPath(p: string) {
  const v = (p || '').trim()
  if (!v) return false
  if (/^([A-Za-z]:)?[\\/]/.test(v)) return false
  return !v.split(/[\\/]/).includes('..')
}
function editStep(i: number, failure = false) {
  editIndex.value = i
  editFailureIndex.value = failure ? i : -1
  const source = failure ? failureDraft.value : draft.value
  editing.value = JSON.parse(JSON.stringify(source[i]))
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
  if (editing.value.type === 'registry_push') {
    if (!editing.value.registry_id) { ElMessage.warning('请选择镜像仓库'); return }
  }
  if (editing.value.type === 'zip_archive') {
    if (!isBuildRelPath(editing.value.source_path || '')) { ElMessage.warning('请填写构建目录内的源文件夹路径'); return }
    if (editing.value.archive_path && !isBuildRelPath(editing.value.archive_path)) {
      ElMessage.warning('压缩包路径必须是构建目录内的相对路径'); return
    }
    editing.value.timeout = editing.value.timeout || 30
  }
  if (editing.value.type === 'transfer_files') {
    if (!isBuildRelPath(editing.value.source_path || '')) { ElMessage.warning('请填写构建目录内的源文件或文件夹路径'); return }
    if (!(editing.value.remote_path || '').trim()) { ElMessage.warning('请填写远程目标目录'); return }
    editing.value.timeout = editing.value.timeout || 30
  }
  const target = editFailureIndex.value >= 0 ? failureDraft.value : draft.value
  target[editIndex.value] = editing.value
  editing.value = null
}
function removeStep(i: number, failure = false) {
  const target = failure ? failureDraft.value : draft.value
  target.splice(i, 1)
}
function typeInfo(t: StepType) {
  return { script: ['脚本', '#2563eb'], docker_build: ['Docker 构建', '#7c3aed'], deploy: ['部署', '#0891b2'], registry_push: ['推送仓库', '#0d9488'], http_request: ['网络请求', '#059669'], remote_shell: ['远程 Shell', '#ea580c'], zip_archive: ['打包 ZIP', '#d97706'], transfer_files: ['文件传输', '#4f46e5'] }[t]
}
function desc(s: Step) {
  if (s.type === 'script') return s.command || '（未配置指令）'
  if (s.type === 'docker_build') return `Dockerfile: ${s.dockerfile || 'Dockerfile'}\n上下文: ${s.context || '.'}`
  if (s.type === 'registry_push') {
    const reg = registries.value.find(r => r.id === s.registry_id)
    return `${reg ? reg.name : '未选择仓库'}\n目标: ${s.target_image || props.project.image_name || props.project.name}:${s.target_tag || '构建tag'}`
  }
  if (s.type === 'http_request') return `${s.method || 'GET'} ${s.url || '（未配置地址）'}\n期望状态: ${s.expect_status || '2xx'}`
  if (s.type === 'remote_shell') {
    const ids = s.server_ids || []
    const target = ids.length ? `${ids.length} 台指定服务器` : '所有启用服务器'
    return `${s.command || '（未配置指令）'}\n目标: ${target}`
  }
  if (s.type === 'zip_archive') {
    const arc = s.archive_path || ((s.source_path || '').replace(/[\\/]+$/, '') + '.zip')
    return s.remote_path
      ? `打包 ${s.source_path || '（未配置）'} → ${arc}\n解压到: ${s.remote_path}`
      : `打包 ${s.source_path || '（未配置）'} → ${arc}\n仅保存在构建目录`
  }
  if (s.type === 'transfer_files') {
    return `传输 ${s.source_path || '（未配置）'} → ${s.remote_path || '（未配置目录）'}`
  }
  const ids = s.server_ids || []
  if (!ids.length) return `部署镜像到该项目所有启用的服务器，保留最近的可配置数量历史版本`
  const names = ids.map(id => servers.value.find(x => x.id === id)?.name || ('#' + id)).join('、')
  return `部署镜像到：${names}\n保留最近的可配置数量历史版本`
}

// ---------- Vue Flow ----------
function buildFlow(steps: Step[], flow: 'main' | 'failure') {
  const gap = 236
  const y = 60
  const nodes: any[] = []
  const ids: string[] = []
  if (flow === 'main') {
    nodes.push({
      id: 'checkout', type: 'step', position: { x: 40, y }, draggable: false,
      data: { kind: 'checkout', flow, tag: '自动步骤', color: '#64748b', name: '拉取源码',
        desc: `从 Git 克隆 ${props.project.branch} 分支，读取 commit 并生成镜像 tag` },
    })
    ids.push('checkout')
  }
  const prefix = flow === 'main' ? 'step' : 'fstep'
  steps.forEach((s, i) => {
    const id = prefix + '-' + s.id
    ids.push(id)
    nodes.push({
      id, type: 'step', position: { x: 40 + (i + (flow === 'main' ? 1 : 0)) * gap, y }, draggable: canManage.value,
      data: { kind: 'step', flow, index: i, tag: typeInfo(s.type)[0], color: typeInfo(s.type)[1], name: s.name, desc: desc(s), stepType: s.type },
    })
  })
  if (canManage.value) {
    const addId = flow === 'main' ? 'add' : 'fadd'
    ids.push(addId)
    nodes.push({
      id: addId, type: 'step', position: { x: 40 + (steps.length + (flow === 'main' ? 1 : 0)) * gap, y }, draggable: false,
      data: { kind: 'add', flow, tag: '', color: '', name: '添加步骤', desc: '' },
    })
  }
  const edges = ids.slice(0, -1).map((id, i) => ({
    id: flow + '-e-' + i, type: 'default', source: id, target: ids[i + 1], animated: true,
    style: { stroke: flow === 'failure' ? '#ef4444' : '#94a3b8', strokeWidth: 2 },
    markerEnd: { type: MarkerType.ArrowClosed, color: flow === 'failure' ? '#ef4444' : '#94a3b8' },
  }))
  return { nodes, edges }
}
function rebuildFlow() {
  const built = buildFlow(draft.value, 'main')
  flowNodes.value = built.nodes
  flowEdges.value = built.edges
  nextTick(() => { try { fitMain({ padding: 0.1, duration: 250, minZoom: 0.6, maxZoom: 1 }) } catch { /* 首次渲染忽略 */ } })
}
function rebuildFailureFlow() {
  const built = buildFlow(failureDraft.value, 'failure')
  failureFlowNodes.value = built.nodes
  failureFlowEdges.value = built.edges
  nextTick(() => { try { fitFailure({ padding: 0.18, duration: 250, maxZoom: 1.1 }) } catch { /* 首次渲染忽略 */ } })
}
function onNodesChange(changes: any[], flow: 'main' | 'failure') {
  if (flow === 'main') flowNodes.value = applyNodeChanges(changes, flowNodes.value)
  else failureFlowNodes.value = applyNodeChanges(changes, failureFlowNodes.value)
}
function onNodeDragStop({ node }: any, flow: 'main' | 'failure') {
  if (node?.data?.kind !== 'step' || node.data.flow !== flow || !canManage.value) return
  const oldIndex = node.data.index as number
  const nodes = flow === 'main' ? flowNodes.value : failureFlowNodes.value
  const stepNodes = nodes.filter(n => n.data?.kind === 'step')
  const draggedX = node.position?.x ?? 0
  let newIndex = 0
  for (const n of stepNodes) {
    if (n.id === node.id) continue
    if (draggedX > (n.position?.x ?? 0)) newIndex++
  }
  if (newIndex === oldIndex) { flow === 'main' ? rebuildFlow() : rebuildFailureFlow(); return }
  const next = [...(flow === 'main' ? draft.value : failureDraft.value)]
  const [item] = next.splice(oldIndex, 1)
  next.splice(newIndex, 0, item)
  if (flow === 'main') { draft.value = next; rebuildFlow() }
  else { failureDraft.value = next; rebuildFailureFlow() }
  ElMessage.success(`步骤已移动到第 ${newIndex + 1} 位`)
}
function onNodeClick({ node }: any, flow: 'main' | 'failure') {
  const data = node?.data
  if (data?.kind === 'add') openAdd(flow === 'failure')
  else if (data?.kind === 'step') editStep(data.index, flow === 'failure')
}
// servers / registries 加载回来后也要重建画布，否则部署/推送步骤的描述会暂时显示 #编号
watch([draft, failureDraft, canManage, servers, registries, () => props.project.branch], () => { rebuildFlow(); rebuildFailureFlow() }, { deep: true })
onMounted(async () => {
  await Promise.all([loadServers(), loadRegistries()])
  await load()
  rebuildFlow()
  rebuildFailureFlow()
})
</script>

<template>
  <div>
    <div class="spread mb16">
      <div class="row">
        <el-button v-if="canManage && current" type="primary" plain @click="openAdd(false)">+ 添加步骤</el-button>
        <el-button plain @click="openVariables"><el-icon style="margin-right:4px"><Document /></el-icon>构建变量</el-button>
        <el-tag v-if="dirty" type="warning" size="small">未保存的修改</el-tag>
      </div>
      <div class="row">
        <el-button type="primary" :disabled="!canManage || !dirty" :loading="saving" @click="save">保存流水线</el-button>
        <el-button type="success" :disabled="!canBuild || !current || dirty" @click="build">▶ 手动构建</el-button>
      </div>
    </div>

    <div v-if="current" class="card">
      <div class="small muted mb8">点击节点编辑步骤；任意步骤失败时会执行下方失败流水线，然后标记构建失败。</div>
      <div class="flow-canvas">
        <VueFlow
          :id="MAIN_FLOW_ID"
          :nodes="flowNodes" :edges="flowEdges" :nodes-draggable="canManage" :nodes-connectable="false"
          :elements-selectable="false" :zoom-on-double-click="false" :min-zoom="0.35" :max-zoom="1.6" fit-view-on-init
          @nodes-change="(changes: any[]) => onNodesChange(changes, 'main')"
          @node-drag-stop="(e: any) => onNodeDragStop(e, 'main')"
          @node-click="(e: any) => onNodeClick(e, 'main')"
        >
          <template #node-step="{ data }">
            <div class="vf-node" :class="{ 'vf-locked': data.kind !== 'step', 'vf-add': data.kind === 'add' }">
              <Handle type="target" :position="Position.Left" v-if="data.kind !== 'checkout'" />
              <span v-if="data.tag" class="vf-tag" :style="{ background: data.color }">{{ data.tag }}</span>
              <div class="vf-title">{{ data.kind === 'checkout' ? '① ' : data.kind === 'step' ? `${data.index + 2}. ` : '' }}{{ data.name }}</div>
              <div class="vf-desc mono">{{ data.desc || (data.kind === 'add' ? '点击添加新的流水线步骤' : '') }}</div>
              <el-button v-if="data.kind === 'step' && canManage" class="vf-remove" circle size="small" type="danger" plain title="删除该步骤" @click.stop="removeStep(data.index, false)">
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

    <div v-if="current" class="card mt16">
      <div class="failure-head">
        <div>
          <h3>失败流水线</h3>
          <p class="muted small">主流水线任意步骤失败时执行；无论该流水线是否成功，本次构建都会标记为失败。</p>
        </div>
        <el-button v-if="canManage" size="small" type="danger" plain @click="openAdd(true)">+ 添加失败步骤</el-button>
      </div>
      <div class="flow-canvas failure-canvas">
        <VueFlow
          :id="FAILURE_FLOW_ID"
          :nodes="failureFlowNodes" :edges="failureFlowEdges" :nodes-draggable="canManage" :nodes-connectable="false"
          :elements-selectable="false" :zoom-on-double-click="false" :min-zoom="0.35" :max-zoom="1.6" fit-view-on-init
          @nodes-change="(changes: any[]) => onNodesChange(changes, 'failure')"
          @node-drag-stop="(e: any) => onNodeDragStop(e, 'failure')"
          @node-click="(e: any) => onNodeClick(e, 'failure')"
        >
          <template #node-step="{ data }">
            <div class="vf-node" :class="{ 'vf-locked': data.kind !== 'step', 'vf-add': data.kind === 'add' }">
              <Handle type="target" :position="Position.Left" v-if="data.kind !== 'checkout'" />
              <span v-if="data.tag" class="vf-tag" :style="{ background: data.color }">{{ data.tag }}</span>
              <div class="vf-title">{{ data.kind === 'step' ? `${data.index + 1}. ` : '' }}{{ data.name }}</div>
              <div class="vf-desc mono">{{ data.desc || (data.kind === 'add' ? '点击添加失败时执行的步骤' : '') }}</div>
              <el-button v-if="data.kind === 'step' && canManage" class="vf-remove" circle size="small" type="danger" plain title="删除该步骤" @click.stop="removeStep(data.index, true)">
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
      <h3>流水线加载中或不可用</h3>
      <p class="muted">每个项目默认带一条流水线，用于定义从源码到镜像到部署的完整步骤。若无权限管理项目，请联系管理员。</p>
    </div>

    <el-dialog v-model="addDialog" width="640px" class="add-step-dialog" :close-on-click-modal="false">
      <template #header>
        <div class="add-step-header">
          <div class="add-step-header-icon"><el-icon><Plus /></el-icon></div>
          <div>
            <div class="add-step-header-title">添加流水线步骤</div>
            <div class="add-step-header-sub">{{ addToFailure ? '添加到失败流水线，主流程失败时执行' : '选择步骤类型，添加后可在流程图中拖动排序' }}</div>
          </div>
        </div>
      </template>
      <div class="add-step-intro">
        <div class="add-step-intro-icon"><el-icon><VideoPlay /></el-icon></div>
        <div>
          <div class="add-step-intro-title">构建流程由你组合</div>
          <div class="add-step-intro-desc">{{ addToFailure ? '这里的步骤会在主流水线失败后统一执行。' : '每个步骤按顺序执行，任意步骤失败后先执行失败流水线，再标记构建失败。' }}</div>
        </div>
      </div>
      <div class="add-step-grid">
        <button v-for="opt in stepOptions" :key="opt.type" type="button" class="add-step-card" :class="'add-step-card--' + opt.cls" @click="addStep(opt.type)">
          <span class="add-step-icon"><el-icon><component :is="opt.icon" /></el-icon></span>
          <span class="add-step-text">
            <span class="add-step-title">{{ opt.title }}</span>
            <span class="add-step-desc">{{ opt.desc }}</span>
          </span>
        </button>
      </div>
    </el-dialog>

    <el-dialog :model-value="editing !== null" :title="editFailureIndex >= 0 ? '编辑失败流水线步骤' : '编辑步骤'" width="560px" @close="editing = null">
      <el-form v-if="editing" :model="editing" label-width="100px">
        <el-form-item label="步骤名称"><el-input v-model="editing.name" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="editing.type" disabled>
            <el-option label="执行脚本" value="script" />
            <el-option label="Docker 构建" value="docker_build" />
            <el-option label="部署" value="deploy" />
            <el-option label="网络请求" value="http_request" />
            <el-option label="远程 Shell" value="remote_shell" />
            <el-option label="推送镜像到仓库" value="registry_push" />
            <el-option label="打包为 ZIP" value="zip_archive" />
            <el-option label="传输文件到服务器" value="transfer_files" />
          </el-select>
        </el-form-item>
        <template v-if="editing.type === 'script'">
          <el-form-item label="工作目录"><el-input v-model="editing.working_dir" placeholder="留空为源码根目录" /></el-form-item>
          <el-form-item label="操作指令">
            <el-input v-model="editing.command" type="textarea" :rows="8" placeholder="npm install&#10;npm run build" class="mono" />
            <div class="small muted mt8">支持多行，按顺序在同一个 shell 中执行；Linux/macOS 使用 bash，Windows 默认使用 cmd.exe（可通过 CICD_SHELL 覆盖）。</div>
            <div class="small muted mt8">可使用构建变量，<el-link type="primary" :underline="false" @click="openVariables">查看全部变量</el-link></div>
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
          <el-form-item label="请求地址"><el-input v-model="editing.url" placeholder="https://example.com/hook" /></el-form-item>
          <el-form-item label="请求头">
            <el-input v-model="editing.headers" type="textarea" :rows="4" placeholder="Content-Type: application/json&#10;Authorization: Bearer token" class="mono" />
            <div class="small muted mt8">每行一个，格式「Key: Value」；# 开头的行会被忽略。</div>
          </el-form-item>
          <el-form-item label="请求体"><el-input v-model="editing.body" type="textarea" :rows="5" placeholder='{"project":"${PROJECT_NAME}"}' class="mono" /></el-form-item>
          <el-form-item label="超时（秒）"><el-input-number v-model="editing.timeout" :min="1" :max="300" /></el-form-item>
          <el-form-item label="期望状态"><el-input-number v-model="editing.expect_status" :min="0" :max="599" /></el-form-item>
        </template>
        <template v-if="editing.type === 'remote_shell'">
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="工作目录"><el-input v-model="editing.working_dir" placeholder="留空则使用服务器默认目录" /></el-form-item>
          <el-form-item label="Shell 指令"><el-input v-model="editing.command" type="textarea" :rows="8" class="mono" placeholder="echo hello&#10;systemctl restart nginx" /></el-form-item>
          <el-form-item label="超时（秒）"><el-input-number v-model="editing.timeout" :min="1" :max="300" /></el-form-item>
          <el-alert type="info" :closable="false" title="支持构建变量，点击「构建变量」查看全部。" />
        </template>
        <template v-if="editing.type === 'deploy'">
          <el-form-item label="镜像来源">
            <el-radio-group v-model="editing.image_source">
              <el-radio value="local">本地传输（docker save / load）</el-radio>
              <el-radio value="registry">镜像仓库（远端 docker pull）</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="editing.image_source === 'registry'" label="镜像仓库">
            <el-select v-model="editing.registry_id" placeholder="选择仓库" style="width:100%">
              <el-option v-for="r in registries" :key="r.id" :label="r.name + ' (' + r.address + ')'" :value="r.id" />
            </el-select>
            <div class="small muted mt8">远端服务器会用该仓库凭证登录并拉取镜像，需先执行「推送镜像到仓库」步骤。</div>
          </el-form-item>
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-alert type="info" :closable="false" title="镜像会分发到所选服务器，保留版本数可在「系统维护」中配置，并可在「历史版本 / 回滚」中快速回退。" />
        </template>
        <template v-if="editing.type === 'registry_push'">
          <el-form-item label="镜像仓库">
            <el-select v-model="editing.registry_id" placeholder="选择仓库" style="width:100%">
              <el-option v-for="r in registries" :key="r.id" :label="r.name + ' (' + r.address + ')'" :value="r.id" />
            </el-select>
            <div v-if="!registries.length" class="small muted mt8">暂无启用的仓库，请先在左侧「镜像仓库」中添加。</div>
          </el-form-item>
          <el-form-item label="源镜像">
            <el-input v-model="editing.source_image" placeholder="留空使用本次构建的镜像 tag" />
            <div class="small muted mt8">留空则用前面 docker_build 步骤产出的镜像；也可填写完整镜像名。</div>
          </el-form-item>
          <el-form-item label="目标镜像名">
            <el-input v-model="editing.target_image" placeholder="留空使用项目镜像名" />
          </el-form-item>
          <el-form-item label="目标 Tag">
            <el-input v-model="editing.target_tag" placeholder="留空使用构建 tag" />
          </el-form-item>
          <el-alert type="info" :closable="false" title="最终推送地址 = 仓库地址 / 命名空间 / 目标镜像名 : 目标Tag。支持构建变量。" />
        </template>
        <template v-if="editing.type === 'zip_archive'">
          <el-form-item label="源文件夹">
            <el-input v-model="editing.source_path" placeholder="dist" />
            <div class="small muted mt8">只能是构建目录下的相对路径，如 dist、build/output。</div>
          </el-form-item>
          <el-form-item label="压缩包路径">
            <el-input v-model="editing.archive_path" placeholder="留空则使用 源文件夹名.zip" />
            <div class="small muted mt8">压缩包会保存在构建目录下（如 dist.zip），随构建工作区一起被系统自动清理。</div>
          </el-form-item>
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="远程解压目录">
            <el-input v-model="editing.remote_path" placeholder="/opt/myapp" />
            <div class="small muted mt8">留空表示只打包不上传；填写后会把 zip 上传到所选服务器并解压到该目录（需服务器已安装 unzip）。</div>
          </el-form-item>
          <el-form-item label="超时（秒）"><el-input-number v-model="editing.timeout" :min="1" :max="300" /></el-form-item>
          <el-alert type="info" :closable="false" title="路径支持构建变量，如 ${BUILD_NO}；所有压缩包都保存在构建目录内。" />
        </template>
        <template v-if="editing.type === 'transfer_files'">
          <el-form-item label="源文件或文件夹">
            <el-input v-model="editing.source_path" placeholder="dist/app.zip 或 dist" />
            <div class="small muted mt8">只能是构建目录下的相对路径，禁止 .. 越界。</div>
          </el-form-item>
          <el-form-item label="目标服务器">
            <el-select v-model="editing.server_ids" multiple collapse-tags collapse-tags-tooltip placeholder="全部启用的服务器" style="width:100%">
              <el-option v-for="s in servers" :key="s.id" :label="s.name + (s.enabled ? '' : '（已停用）')" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="远程目标目录">
            <el-input v-model="editing.remote_path" placeholder="/opt/myapp/release" />
            <div class="small muted mt8">文件按原名放入该目录；文件夹会以同名子目录传输到该目录下。</div>
          </el-form-item>
          <el-form-item label="超时（秒）"><el-input-number v-model="editing.timeout" :min="1" :max="300" /></el-form-item>
          <el-alert type="info" :closable="false" title="通过 SSH 流式传输，无需在服务器额外安装 scp。路径支持构建变量。" />
        </template>
      </el-form>
      <template #footer><el-button @click="editing = null">取消</el-button><el-button type="primary" @click="confirmStep">确定</el-button></template>
    </el-dialog>

    <el-dialog v-model="varsDialog" title="构建变量" width="720px">
      <div class="vars-intro">
        在脚本、网络请求、远程 Shell 步骤中使用 <code>${变量名}</code>，构建时会自动替换为本次构建的实际值。点击变量名可复制。
      </div>
      <el-table :data="buildVariables" v-loading="varsLoading" size="small" border class="mt16">
        <el-table-column label="变量名" width="170">
          <template #default="{ row }">
            <el-button link type="primary" class="mono var-name" @click="copyVariable(row.name)">${{ row.name }}</el-button>
          </template>
        </el-table-column>
        <el-table-column label="说明" prop="description" />
        <el-table-column label="示例值" width="180">
          <template #default="{ row }"><code class="var-example">{{ row.example }}</code></template>
        </el-table-column>
      </el-table>
      <template v-if="projectVars.length">
        <div class="vars-section-title mt16">项目自定义变量 <span class="muted small">（在项目「构建变量」页维护，内置变量同名时以内置为准）</span></div>
        <el-table :data="projectVars" size="small" border class="mt8">
          <el-table-column label="变量名" width="170">
            <template #default="{ row }">
              <el-button link type="primary" class="mono var-name" @click="copyVariable(row.name)">${{ row.name }}</el-button>
            </template>
          </el-table-column>
          <el-table-column label="说明" min-width="220">
            <template #default><span class="muted small">值在项目「构建变量」页维护，此处不展示</span></template>
          </el-table-column>
        </el-table>
      </template>
      <div class="small muted mt16">未识别的变量会保持原样，仍交给 shell 处理（例如 <code>${HOME}</code>）。</div>
      <template #footer><el-button @click="varsDialog = false">关闭</el-button></template>
    </el-dialog>
  </div>
</template>

<style scoped>
.empty-pipeline { text-align: center; padding: 50px 20px; }
.empty-icon { font-size: 44px; color: var(--brand); margin-bottom: 8px; }
.empty-pipeline h3 { margin: 0 0 6px; font-size: 17px; }
.empty-pipeline p { margin: 0 0 18px; font-size: 13px; }
.flow-canvas { height: 320px; border: 1px solid var(--border); border-radius: 10px; background: #fbfcfe; overflow: hidden; }
.failure-canvas { height: 260px; background: #fff9f9; border-color: #fecaca; }
.failure-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.failure-head h3 { margin: 0 0 4px; font-size: 16px; color: #b91c1c; }
.failure-head p { margin: 0; }
.vf-node { width: 206px; min-height: 128px; background: #fff; border: 1px solid var(--border); border-radius: 10px;
  padding: 12px; cursor: pointer; box-shadow: 0 2px 8px rgba(15,23,42,.06); transition: .15s; position: relative; }
.vf-node:hover { border-color: var(--brand); box-shadow: 0 6px 18px rgba(37,99,235,.16); transform: translateY(-2px); }
.vf-node.vf-locked { background: #f8fafc; cursor: default; }
.vf-node.vf-add { border-style: dashed; display: flex; flex-direction: column; align-items: center; justify-content: center;
  text-align: center; color: var(--muted); }
.failure-canvas .vf-node.vf-add { border-color: #fca5a5; color: #dc2626; }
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
.add-step-card--registry .add-step-icon { background: linear-gradient(135deg, #2dd4bf, #0d9488); }
.add-step-card--zip .add-step-icon { background: linear-gradient(135deg, #fbbf24, #d97706); }
.add-step-card--transfer .add-step-icon { background: linear-gradient(135deg, #818cf8, #4f46e5); }
.add-step-text { display: flex; flex-direction: column; gap: 5px; min-width: 0; padding-right: 16px; }
.add-step-title { font-size: 14px; font-weight: 700; color: #0f172a; }
.add-step-desc { font-size: 12px; line-height: 1.5; color: var(--muted); }
:deep(.add-step-dialog .el-dialog__header) { border-bottom: 1px solid var(--border); padding: 18px 24px; margin-right: 0; }
:deep(.add-step-dialog .el-dialog__body) { padding: 20px 24px 24px; }
:deep(.add-step-dialog .el-dialog__headerbtn) { top: 18px; right: 20px; }
@media (max-width: 640px) { .add-step-grid { grid-template-columns: 1fr; } }
:deep(.vue-flow__node) { cursor: default; }
:deep(.vue-flow__controls-button) { background: #fff; border-bottom: 1px solid var(--border); }
.vars-intro { font-size: 13px; line-height: 1.7; color: var(--muted); }
.vars-section-title { font-size: 14px; font-weight: 650; color: var(--text); }
.vars-intro code, .var-example { background: #f1f5f9; padding: 1px 5px; border-radius: 4px; font-size: 12px; }
.var-name { font-size: 13px; font-weight: 600; }
.var-example { color: #0f172a; }
</style>
