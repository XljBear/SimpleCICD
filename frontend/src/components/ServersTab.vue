<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api'
import type { DeployServer, Project } from '../types'

const props = defineProps<{ project: Project }>()
const list = ref<DeployServer[]>([])
const loading = ref(false)

async function load() {
  loading.value = true
  try { list.value = await api.servers.list(props.project.id) }
  finally { loading.value = false }
}
onMounted(load)
</script>

<template>
  <div>
    <el-table :data="list" stripe size="small" v-loading="loading">
      <el-table-column label="服务器名称" prop="name" min-width="180" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }"><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
      </el-table-column>
    </el-table>
    <el-empty v-if="!loading && !list.length" description="该项目尚未配置部署服务器" />
  </div>
</template>
