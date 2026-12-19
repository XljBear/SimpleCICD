<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import type { DeployRecord, Project } from '../types'

const props = defineProps<{ project: Project }>()
const list = ref<DeployRecord[]>([])
const logRecord = ref<DeployRecord | null>(null)
const canManage = computed(() => (props.project.my_permission ?? -1) >= 2)

async function load() { list.value = await api.records.list(props.project.id) }
async function rollback(r: DeployRecord) {
  if (!r.image_tag) { ElMessage.warning('该记录没有镜像 tag'); return }
  await ElMessageBox.confirm(
    `将服务器「${r.server_name}」回滚到镜像 ${r.image_tag}？当前运行的容器会被替换，回滚也会写入历史记录。`,
    '确认回滚', { type: 'warning', confirmButtonText: '立即回滚' },
  )
  try {
    const res: any = await api.records.rollback(r.id)
    ElMessage.success(res?.message || '回滚完成'); load()
  } catch (e: any) { ElMessage.error(e.message) }
}
onMounted(load)
</script>

<template>
  <div>
    <div class="spread mb16">
      <div class="muted small">每次部署与回滚都会留痕。每台服务器保留的镜像版本数可在「系统维护」中配置，选择历史记录即可快速回滚。</div>
      <el-button text @click="load">刷新</el-button>
    </div>
    <el-table :data="list" stripe size="small">
      <el-table-column label="#" width="64" prop="id" />
      <el-table-column label="时间" width="170"><template #default="{ row }"><span class="small">{{ row.created_at }}</span></template></el-table-column>
      <el-table-column label="服务器" min-width="130" prop="server_name" />
      <el-table-column label="操作" width="90">
        <template #default="{ row }"><el-tag size="small" :type="row.action === 'rollback' ? 'warning' : 'primary'">{{ row.action === 'rollback' ? '回滚' : '部署' }}</el-tag></template>
      </el-table-column>
      <el-table-column label="镜像 Tag" min-width="220">
        <template #default="{ row }"><code class="mono">{{ row.image_tag }}</code></template>
      </el-table-column>
      <el-table-column label="结果" width="90">
        <template #default="{ row }"><span class="badge" :class="row.status">{{ row.status }}</span></template>
      </el-table-column>
      <el-table-column label="操作人" width="110" prop="operator" />
      <el-table-column label="详情 / 回滚" width="170">
        <template #default="{ row }">
          <el-button link size="small" @click="logRecord = row">日志</el-button>
          <el-button v-if="canManage && row.status === 'success'" link size="small" type="warning" @click="rollback(row)">回滚</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-empty v-if="!list.length" description="暂无部署记录" />

    <el-dialog :model-value="!!logRecord" title="部署 / 回滚日志" width="760px" @close="logRecord = null">
      <div class="small muted mb8" v-if="logRecord">
        #{{ logRecord.id }} · {{ logRecord.server_name }} · {{ logRecord.image_tag }} · {{ logRecord.created_at }}
      </div>
      <div class="log-box">{{ logRecord?.output || '（无输出）' }}</div>
    </el-dialog>
  </div>
</template>
