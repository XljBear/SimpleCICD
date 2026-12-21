<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { InfoFilled } from '@element-plus/icons-vue'
import { api } from '../api'
import { useAuth } from '../stores'
import type { Project, ProjectImageStats, ProjectImageCleanResult } from '../types'

const props = defineProps<{ project: Project }>()
const auth = useAuth()
const loading = ref(false)
const cleaning = ref(false)
const stats = ref<ProjectImageStats | null>(null)
const result = ref<ProjectImageCleanResult | null>(null)
const keep = ref(7)

const canManage = () => auth.isAdmin || (props.project.my_permission ?? -1) >= 2
const buildImages = () => (stats.value?.images || []).filter(i => i.build_id > 0)
const otherImages = () => (stats.value?.images || []).filter(i => i.build_id === 0)

async function load() {
  loading.value = true
  try { stats.value = await api.projects.images(props.project.id) }
  catch (e: any) { ElMessage.error(e.message) }
  finally { loading.value = false }
}

async function cleanup() {
  if (keep.value < 0 || keep.value > 100) { ElMessage.warning('保留数量需在 0 到 100 之间'); return }
  const removable = Math.max(0, buildImages().length - keep.value)
  if (removable === 0) { ElMessage.info('没有需要清理的旧镜像'); return }
  await ElMessageBox.confirm(
    `将删除本项目本地构建机上 ${removable} 个旧镜像（保留最近 ${keep.value} 个）。其他项目镜像与 latest 标签不受影响。此操作不可撤销。`,
    '确认清理旧镜像', { type: 'warning', confirmButtonText: '开始清理' },
  )
  cleaning.value = true
  try {
    result.value = await api.projects.cleanImages(props.project.id, keep.value)
    ElMessage.success(`已清理 ${result.value.removed.length} 个镜像，释放 ${result.value.freed}`)
    await load()
  } catch (e: any) { ElMessage.error(e.message) }
  finally { cleaning.value = false }
}

onMounted(load)
</script>

<template>
  <div class="images-tab">
    <div class="spread" style="align-items:flex-start">
      <div>
        <h3 style="margin:0 0 6px">本地构建镜像</h3>
        <p class="muted small">构建机上镜像名为 <code class="mono">{{ project.image_name || '（未配置）' }}</code> 的镜像，按构建号从新到旧排列。构建成功后一般会自动删除本地副本，这里清理的是残留的历史版本。</p>
      </div>
      <el-button size="small" text :loading="loading" @click="load">刷新</el-button>
    </div>

    <template v-if="stats?.available">
      <div class="img-summary mt16">
        <div><span class="stat-label">镜像总数</span><b>{{ stats.images.length }}</b></div>
        <div><span class="stat-label">构建版本</span><b>{{ buildImages().length }}</b></div>
        <div><span class="stat-label">占用空间</span><b>{{ stats.total_size }}</b></div>
      </div>

      <el-table :data="stats.images" size="small" border class="mt16" v-loading="loading">
        <el-table-column label="镜像 Tag" min-width="200">
          <template #default="{ row }">
            <code class="mono">{{ row.tag }}</code>
            <el-tag v-if="row.build_id > 0" size="small" type="success" class="ml8">构建 #{{ row.build_id }}</el-tag>
            <el-tag v-else size="small" type="info" class="ml8">非构建</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="Commit" width="130">
          <template #default="{ row }"><code class="mono small">{{ row.commit || '-' }}</code></template>
        </el-table-column>
        <el-table-column label="大小" width="100" prop="size" />
        <el-table-column label="创建时间" min-width="210" prop="created_at" />
      </el-table>

      <div v-if="canManage()" class="img-clean mt16">
        <div class="row wrap" style="gap:10px;align-items:center">
          <span class="small">保留最近</span>
          <el-input-number v-model="keep" :min="0" :max="100" size="small" />
          <span class="small">个构建版本</span>
          <el-button type="danger" plain size="small" :loading="cleaning" @click="cleanup">清理旧镜像</el-button>
        </div>
        <div class="small muted mt8">仅删除形如 <code class="mono">b构建号-commit</code> 的镜像；<code class="mono">latest</code> 等非构建标签与其他项目镜像不受影响。</div>
      </div>

      <div v-if="result" class="mt16">
        <el-alert type="success" :closable="false" :title="`已清理 ${result.removed.length} 个镜像，释放 ${result.freed}`" />
        <div v-if="result.removed.length" class="log-box mt8">{{ result.removed.join('\n') }}</div>
      </div>
    </template>

    <div v-else class="img-unavailable mt16">
      <span>无法读取本地镜像</span>
      <el-tooltip v-if="stats?.error" :content="stats.error" placement="top" effect="dark">
        <span class="img-detail"><el-icon><InfoFilled /></el-icon>详情</span>
      </el-tooltip>
      <div class="small muted mt8">请确认构建机 Docker 服务已启动，且当前用户有权限执行 docker 命令。</div>
    </div>
  </div>
</template>

<style scoped>
.images-tab { padding: 4px 0; }
.img-summary { display: flex; gap: 32px; background: var(--bg); border-radius: 10px; padding: 14px 20px; }
.img-summary > div { display: flex; flex-direction: column; gap: 4px; }
.img-summary b { font-size: 18px; }
.stat-label { font-size: 12px; color: var(--muted); }
.ml8 { margin-left: 8px; }
.img-clean { padding: 16px 20px; border: 1px solid var(--border); border-radius: 10px; }
.img-unavailable { background: var(--bg); border: 1px solid var(--border); border-radius: 10px; padding: 16px 20px; font-size: 14px; font-weight: 600; }
.img-detail { display: inline-flex; align-items: center; gap: 3px; margin-left: 10px; font-size: 12px; font-weight: 500; color: var(--brand); cursor: help; border-bottom: 1px dashed var(--brand); }
.log-box { background: #111827; color: #d1d5db; border-radius: 8px; padding: 14px; font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; line-height: 1.6; white-space: pre-wrap; max-height: 240px; overflow: auto; }
</style>
