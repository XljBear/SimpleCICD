<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Link } from '@element-plus/icons-vue'
import { api } from '../api'
import type { Registry } from '../types'

const list = ref<Registry[]>([])
const loading = ref(false)
const dialog = ref(false)
const editing = ref(false)
const form = reactive({ id: 0, name: '', address: '', username: '', password: '', namespace: '', enabled: true })
const testing = ref(false)

async function load() {
  loading.value = true
  try { list.value = await api.registries.list() }
  catch (e: any) { ElMessage.error(e.message) }
  finally { loading.value = false }
}
function openAdd() {
  editing.value = false
  Object.assign(form, { id: 0, name: '', address: '', username: '', password: '', namespace: '', enabled: true })
  dialog.value = true
}
function openEdit(r: Registry) {
  editing.value = true
  Object.assign(form, {
    id: r.id, name: r.name, address: r.address, username: r.username,
    password: '', namespace: r.namespace, enabled: r.enabled,
  })
  dialog.value = true
}
async function save() {
  if (!form.name.trim() || !form.address.trim()) { ElMessage.warning('名称和仓库地址不能为空'); return }
  try {
    await api.registries.save({
      id: editing.value ? form.id : undefined,
      name: form.name.trim(), address: form.address.trim(), username: form.username.trim(),
      password: form.password, namespace: form.namespace.trim(), enabled: form.enabled,
    } as any)
    ElMessage.success('已保存'); dialog.value = false; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(r: Registry) {
  await ElMessageBox.confirm(`删除镜像仓库「${r.name}」？使用它的流水线步骤将无法推送或拉取。`, '警告', { type: 'warning' })
  try { await api.registries.remove(r.id); ElMessage.success('已删除'); load() }
  catch (e: any) { ElMessage.error(e.message) }
}
async function test() {
  if (!form.address.trim()) { ElMessage.warning('请填写仓库地址'); return }
  testing.value = true
  try {
    const r = await api.registries.test({ id: editing.value ? form.id : undefined, address: form.address.trim(), username: form.username.trim(), password: form.password })
    ElMessage.success(r.message || '连接成功')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { testing.value = false }
}
onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>镜像仓库</h1><div class="desc">管理 Docker Registry，用于流水线推送镜像和部署时拉取镜像</div></div>
      <div class="row"><el-button type="primary" @click="openAdd">+ 新增仓库</el-button></div>
    </div>

    <div class="card">
      <el-table :data="list" stripe size="small" v-loading="loading">
        <el-table-column label="#" width="60" prop="id" />
        <el-table-column label="名称" prop="name" min-width="140" />
        <el-table-column label="仓库地址" min-width="200">
          <template #default="{ row }"><code class="mono small">{{ row.address }}</code></template>
        </el-table-column>
        <el-table-column label="命名空间" prop="namespace" min-width="120" />
        <el-table-column label="用户名" prop="username" min-width="120" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><span class="badge" :class="row.enabled ? 'success' : 'queued'">{{ row.enabled ? '启用' : '停用' }}</span></template>
        </el-table-column>
        <el-table-column label="操作" width="160">
          <template #default="{ row }">
            <el-button link size="small" @click="openEdit(row)">编辑</el-button>
            <el-button link size="small" type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!list.length" description="还没有镜像仓库，点击右上角新增" />
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑镜像仓库' : '新增镜像仓库'" width="560px">
      <el-form label-width="90px">
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="例如 内网 Harbor" /></el-form-item>
        <el-form-item label="仓库地址">
          <el-input v-model="form.address" placeholder="registry.example.com:5000" />
          <div class="small muted mt8">不含协议头（如 https://），可带端口。推送/拉取时会自动拼接到镜像名前。</div>
        </el-form-item>
        <el-form-item label="命名空间"><el-input v-model="form.namespace" placeholder="可选，如 my-team" /></el-form-item>
        <el-form-item label="用户名"><el-input v-model="form.username" placeholder="匿名仓库可留空" /></el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password :placeholder="editing ? '留空表示不修改' : '仓库密码'" />
        </el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <div class="reg-footer">
          <el-button plain @click="test" :loading="testing" class="reg-test-btn">
            <el-icon class="reg-test-icon"><Link /></el-icon>测试连接
          </el-button>
          <div class="reg-footer-actions">
            <el-button @click="dialog = false">取消</el-button>
            <el-button type="primary" @click="save">保存</el-button>
          </div>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.reg-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.reg-footer-actions { display: flex; align-items: center; gap: 8px; }
.reg-test-btn { color: var(--muted); border-color: var(--border); }
.reg-test-btn:hover { color: var(--brand); border-color: var(--brand); }
.reg-test-icon { margin-right: 4px; }
</style>
