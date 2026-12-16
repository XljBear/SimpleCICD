<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'
import type { User } from '../types'

const auth = useAuth()
const list = ref<User[]>([])
const form = reactive({ username: '', password: '', role: 'developer' })
const dialog = ref(false)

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
onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>用户管理</h1><div class="desc">管理员可创建开发人员并分配系统角色；项目级权限在项目中分配</div></div>
      <el-button type="primary" @click="dialog = true">+ 新建用户</el-button>
    </div>
    <div class="card">
      <el-table :data="list" stripe size="small">
        <el-table-column label="#" width="60" prop="id" />
        <el-table-column label="用户名" prop="username" min-width="160" />
        <el-table-column label="系统角色" width="130">
          <template #default="{ row }"><el-tag size="small" :type="row.role === 'admin' ? 'danger' : 'info'">{{ row.role === 'admin' ? '管理员' : '开发人员' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="创建时间" width="190" prop="created_at" />
        <el-table-column label="操作" width="220">
          <template #default="{ row }">
            <el-button v-if="row.id !== auth.user?.id" link size="small" @click="changeRole(row)">{{ row.role === 'admin' ? '降为开发' : '设为管理员' }}</el-button>
            <el-button v-if="row.id !== auth.user?.id" link size="small" type="danger" @click="remove(row)">删除</el-button>
            <span v-else class="muted small">当前登录</span>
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
  </div>
</template>
