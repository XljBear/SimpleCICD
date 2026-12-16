<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'
import type { DeployServer, Project, SSHKey } from '../types'

const auth = useAuth()
const list = ref<DeployServer[]>([])
const projects = ref<Project[]>([])
const keys = ref<SSHKey[]>([])
const loading = ref(false)
const dialog = ref(false)
const editing = ref(false)
const form = reactive<Partial<DeployServer>>({})
const projectName = (id: number) => projects.value.find(p => p.id === id)?.name || `#${id}`

async function load() {
  loading.value = true
  try {
    list.value = await api.servers.listAll()
    projects.value = await api.projects.list()
    keys.value = await api.keys.list()
  } catch (e: any) { ElMessage.error(e.message) }
  finally { loading.value = false }
}
function canManage(p?: number) {
  return (projects.value.find(x => x.id === p)?.my_permission ?? (auth.isAdmin ? 3 : -1)) >= 2
}
function create() {
  editing.value = false
  Object.assign(form, {
    project_ids: projects.value.length ? [projects.value[0].id] : [], project_id: projects.value[0]?.id || 0,
    name: '', host: '', port: 22, user: 'root',
    auth_type: 'key', ssh_key_id: projects.value[0]?.ssh_key_id || 0, password: '', enabled: true,
  })
  dialog.value = true
}
function edit(s: DeployServer) {
  editing.value = true
  const copy = JSON.parse(JSON.stringify(s))
  copy.project_ids = s.project_ids?.length ? [...s.project_ids] : [s.project_id]
  Object.assign(form, copy, { password: '' })
  dialog.value = true
}
async function save() {
  if (!form.project_ids?.length || !form.name || !form.host) { ElMessage.warning('至少选择一个项目，并填写名称和主机地址'); return }
  if (form.auth_type === 'key' && !form.ssh_key_id) { ElMessage.warning('请选择 SSH 私钥'); return }
  const payload = { ...form, project_id: form.project_ids[0] }
  try {
    await api.servers.save(payload)
    ElMessage.success('服务器已保存'); dialog.value = false; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(s: DeployServer) {
  await ElMessageBox.confirm(`删除服务器「${s.name}」？`, '提示', { type: 'warning' })
  try { await api.servers.remove(s.id); ElMessage.success('已删除'); load() }
  catch (e: any) { ElMessage.error(e.message) }
}
const authLabel = (s: DeployServer) => s.auth_type === 'password' ? '密码' : '私钥'

onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>部署服务器</h1><div class="desc">集中管理所有部署目标；部署目录与部署方式在各项目的「部署配置」中设置</div></div>
      <el-button v-if="auth.isAdmin" type="primary" @click="create">+ 添加服务器</el-button>
    </div>

    <div v-loading="loading" class="card">
      <el-table :data="list" stripe size="small">
        <el-table-column label="名称" prop="name" min-width="120" />
        <el-table-column label="所属项目" min-width="160">
          <template #default="{ row }">
            <div class="row wrap" style="gap:3px">
              <el-tag v-for="id in (row.project_ids?.length ? row.project_ids : [row.project_id])" :key="id" size="small" type="info">{{ projectName(id) }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="地址" min-width="180">
          <template #default="{ row }"><span class="mono">{{ row.user }}@{{ row.host }}:{{ row.port }}</span></template>
        </el-table-column>
        <el-table-column label="认证" width="90"><template #default="{ row }">{{ authLabel(row) }}</template></el-table-column>
        <el-table-column label="状态" width="80">
          <template #default="{ row }"><el-tag size="small" :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="130">
          <template #default="{ row }">
            <el-button v-if="canManage(row.project_id)" link size="small" @click="edit(row)">编辑</el-button>
            <el-button v-if="canManage(row.project_id)" link size="small" type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !list.length" description="还没有部署服务器" />
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑服务器' : '添加服务器'" width="560px">
      <el-form :model="form" label-width="110px">
        <el-form-item label="所属项目" required>
          <el-select v-model="form.project_ids" multiple collapse-tags collapse-tags-tooltip placeholder="可选择多个项目" style="width:100%">
            <el-option v-for="p in projects.filter(x => x.my_permission === undefined || x.my_permission >= 2 || auth.isAdmin)" :key="p.id" :label="p.name" :value="p.id" />
          </el-select>
          <div class="small muted mt8">该服务器会参与所有选中项目的部署流程</div>
        </el-form-item>
        <el-form-item label="名称" required><el-input v-model="form.name" placeholder="生产服务器 A" /></el-form-item>
        <el-form-item label="主机地址" required><el-input v-model="form.host" placeholder="192.168.1.10" /></el-form-item>
        <el-form-item label="SSH 端口"><el-input-number v-model="form.port" :min="1" :max="65535" /></el-form-item>
        <el-form-item label="SSH 用户"><el-input v-model="form.user" placeholder="root" /></el-form-item>

        <el-form-item label="认证方式">
          <el-radio-group v-model="form.auth_type">
            <el-radio value="key">SSH 私钥</el-radio>
            <el-radio value="password">账号密码</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.auth_type === 'key'" label="SSH 私钥">
          <el-select v-model="form.ssh_key_id" clearable placeholder="使用项目配置的私钥" style="width:100%">
            <el-option v-for="k in keys" :key="k.id" :label="k.name + ' (#' + k.id + ')'" :value="k.id" />
          </el-select>
          <div class="small muted mt8">留空则使用项目级别私钥</div>
        </el-form-item>
        <el-form-item v-else label="密码">
          <el-input v-model="form.password" type="password" show-password :placeholder="editing ? '留空表示不修改密码' : 'SSH 登录密码'" />
        </el-form-item>

        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.mono { font-family: ui-monospace, Menlo, Consolas, monospace; }
</style>
