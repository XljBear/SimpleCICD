<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'
import type { User } from '../types'

const auth = useAuth()
const router = useRouter()
const list = ref<User[]>([])
const form = reactive({ username: '', password: '', role: 'developer' })
const dialog = ref(false)
const editDialog = ref(false)
const editForm = reactive({ id: 0, username: '', password: '' })

async function load() { list.value = await api.users.list() }
async function create() {
  if (!form.username || form.password.length < 6) { ElMessage.warning('用户名必填，密码至少 6 位'); return }
  try {
    await api.users.create(form.username, form.password, form.role)
    ElMessage.success('用户已创建'); dialog.value = false; form.username = ''; form.password = ''
    load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(u: User) {
  await ElMessageBox.confirm(`删除用户 ${u.username}？`, '提示', { type: 'warning' })
  try { await api.users.remove(u.id); ElMessage.success('已删除'); load() } catch (e: any) { ElMessage.error(e.message) }
}
async function changeRole(u: User) {
  const role = u.role === 'admin' ? 'developer' : 'admin'
  await api.users.role(u.id, role); ElMessage.success('角色已更新'); load()
}
function openEdit(u: User) {
  editForm.id = u.id; editForm.username = u.username; editForm.password = ''
  editDialog.value = true
}
async function saveEdit() {
  if (!editForm.username.trim()) { ElMessage.warning('用户名不能为空'); return }
  try {
    await api.users.update(editForm.id, {
      username: editForm.username.trim(),
      password: editForm.password || undefined,
    })
    ElMessage.success('用户已更新'); editDialog.value = false; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>用户管理</h1><div class="desc">管理员可创建/编辑用户并分配系统角色；个人账号密码在账号设置中修改</div></div>
      <el-button type="primary" @click="dialog = true">+ 新建用户</el-button>
    </div>
    <div class="card">
      <el-table :data="list" stripe size="small">
        <el-table-column label="#" width="60" prop="id" />
        <el-table-column label="用户名" prop="username" min-width="160" />
        <el-table-column label="系统角色" width="130">
          <template #default="{ row }"><el-tag size="small" :type="row.role === 'admin' ? 'danger' : 'info'">{{ row.role === 'admin' ? '管理员' : '开发人员' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="两步验证" width="120">
          <template #default="{ row }">
            <el-tag size="small" :type="row.two_factor_enabled ? 'success' : 'info'" effect="plain">
              {{ row.two_factor_enabled ? '已开启' : '未开启' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" width="190" prop="created_at" />
        <el-table-column label="操作" width="300">
          <template #default="{ row }">
            <template v-if="row.id !== auth.user?.id">
              <el-button link size="small" @click="openEdit(row)">编辑</el-button>
              <el-button link size="small" @click="changeRole(row)">{{ row.role === 'admin' ? '降为开发' : '设为管理员' }}</el-button>
              <el-button link size="small" type="danger" @click="remove(row)">删除</el-button>
            </template>
            <el-button v-else link size="small" @click="router.push('/profile')">账号设置</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialog" title="新建用户" width="440px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="用户名"><el-input v-model="form.username" /></el-form-item>
        <el-form-item label="密码"><el-input v-model="form.password" type="password" show-password /></el-form-item>
        <el-form-item label="角色">
          <el-select v-model="form.role"><el-option label="开发人员" value="developer" /><el-option label="管理员" value="admin" /></el-select>
        </el-form-item>
      </el-form>
      <template #footer><el-button @click="dialog = false">取消</el-button><el-button type="primary" @click="create">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="editDialog" title="编辑用户" width="440px">
      <el-form :model="editForm" label-width="90px">
        <el-form-item label="用户名"><el-input v-model="editForm.username" /></el-form-item>
        <el-form-item label="新密码"><el-input v-model="editForm.password" type="password" show-password placeholder="不填表示保持原密码" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="editDialog = false">取消</el-button><el-button type="primary" @click="saveEdit">保存</el-button></template>
    </el-dialog>
  </div>
</template>
