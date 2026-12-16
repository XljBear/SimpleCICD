<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import type { Member, Project, User } from '../types'

const props = defineProps<{ project: Project }>()
const members = ref<Member[]>([])
const users = ref<Pick<User, 'id' | 'username' | 'role'>[]>([])
const uid = ref<number | null>(null)
const perm = ref('view')
const canManage = computed(() => (props.project.my_permission ?? -1) >= 2)

async function load() {
  members.value = await api.projects.members(props.project.id)
  users.value = await api.users.simple()
}
async function add() {
  if (!uid.value) { ElMessage.warning('请选择用户'); return }
  try {
    await api.projects.addMember(props.project.id, uid.value, perm.value)
    ElMessage.success('已分配'); uid.value = null; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(m: Member) {
  await ElMessageBox.confirm(`移除 ${m.username} 的项目权限？`, '提示', { type: 'warning' })
  await api.projects.removeMember(props.project.id, m.user_id)
  ElMessage.success('已移除'); load()
}
const label: Record<string, string> = { view: '仅可见', build: '可构建', manage: '项目管理' }
onMounted(load)
</script>

<template>
  <div>
    <div class="row mb16" style="justify-content:space-between">
      <div class="muted small">管理员可分配开发人员对项目的可见性与可控性。</div>
      <div class="row" v-if="canManage">
        <el-select v-model="uid" placeholder="选择用户" filterable style="width:180px">
          <el-option v-for="u in users.filter(x => !members.some(m => m.user_id === x.id))" :key="u.id" :label="u.username + (u.role === 'admin' ? '（管理员）' : '')" :value="u.id" />
        </el-select>
        <el-select v-model="perm" style="width:120px">
          <el-option label="仅可见" value="view" />
          <el-option label="可构建" value="build" />
          <el-option label="项目管理" value="manage" />
        </el-select>
        <el-button type="primary" @click="add">添加成员</el-button>
      </div>
    </div>
    <el-table :data="members" stripe size="small">
      <el-table-column label="用户" prop="username" min-width="150" />
      <el-table-column label="角色">
        <template #default="{ row }">
          <el-tag size="small" :type="users.find(u => u.id === row.user_id)?.role === 'admin' ? 'danger' : 'info'">
            {{ users.find(u => u.id === row.user_id)?.role === 'admin' ? '系统管理员' : '开发人员' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="项目权限">
        <template #default="{ row }"><span class="badge" :class="row.permission">{{ label[row.permission] }}</span></template>
      </el-table-column>
      <el-table-column label="操作" width="100" v-if="canManage">
        <template #default="{ row }"><el-button link type="danger" size="small" @click="remove(row)">移除</el-button></template>
      </el-table-column>
    </el-table>
    <div class="small muted mt16">
      权限说明：<b>仅可见</b> 查看项目与构建日志；<b>可构建</b> 额外可手动触发/取消构建；<b>项目管理</b> 可编辑流水线、服务器配置与执行回滚。
    </div>
  </div>
</template>
