<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { View, Hide } from '@element-plus/icons-vue'
import { api } from '../api'
import type { Project, ProjectVariable } from '../types'

const props = defineProps<{ project: Project }>()
const list = ref<ProjectVariable[]>([])
const loading = ref(false)
const canManage = computed(() => (props.project.my_permission ?? -1) >= 2)
const dialog = ref(false)
const editing = ref(false)
const form = reactive({ id: 0, name: '', value: '' })
const saving = ref(false)
const showValues = ref(false)

async function load() {
  loading.value = true
  try { list.value = await api.projects.variables(props.project.id) }
  catch (e: any) { ElMessage.error(e.message) }
  finally { loading.value = false }
}
function openAdd() {
  editing.value = false
  Object.assign(form, { id: 0, name: '', value: '' })
  dialog.value = true
}
function openEdit(v: ProjectVariable) {
  editing.value = true
  Object.assign(form, { id: v.id, name: v.name, value: v.value })
  dialog.value = true
}
async function save() {
  const name = form.name.trim()
  if (!name) { ElMessage.warning('请输入变量名'); return }
  if (!/^[A-Z_][A-Z0-9_]*$/.test(name)) {
    ElMessage.warning('变量名只能包含大写字母、数字和下划线，且不能以数字开头')
    return
  }
  saving.value = true
  try {
    await api.projects.saveVariable(props.project.id, {
      id: editing.value ? form.id : undefined,
      name, value: form.value,
    } as any)
    ElMessage.success('已保存'); dialog.value = false; load()
  } catch (e: any) { ElMessage.error(e.message) }
  finally { saving.value = false }
}
async function remove(v: ProjectVariable) {
  try {
    await ElMessageBox.confirm(`删除变量「${v.name}」？使用它的构建步骤将无法替换该变量。`, '提示', { type: 'warning' })
  } catch { return }
  try { await api.projects.removeVariable(props.project.id, v.id); ElMessage.success('已删除'); load() }
  catch (e: any) { ElMessage.error(e.message) }
}
onMounted(load)
</script>

<template>
  <div>
    <div class="row mb16" style="justify-content:space-between">
      <div class="muted small">项目自定义变量在构建时通过 <code>${变量名}</code> 引用，可用于脚本、网络请求、远程 Shell 和镜像推送步骤。内置变量优先，不可覆盖。</div>
      <div class="row">
        <el-button text size="small" @click="showValues = !showValues">
          <el-icon style="margin-right:4px"><component :is="showValues ? Hide : View" /></el-icon>{{ showValues ? '隐藏值' : '显示值' }}
        </el-button>
        <el-button v-if="canManage" type="primary" @click="openAdd">+ 新增变量</el-button>
      </div>
    </div>

    <el-table :data="list" stripe size="small" v-loading="loading">
      <el-table-column label="变量名" min-width="180">
        <template #default="{ row }"><code class="mono var-name">{{ '${' + row.name + '}' }}</code></template>
      </el-table-column>
      <el-table-column label="值" min-width="220">
        <template #default="{ row }">
          <code v-if="showValues" class="mono var-value">{{ row.value }}</code>
          <span v-else class="muted">••••••••</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="120" v-if="canManage">
        <template #default="{ row }">
          <el-button link size="small" @click="openEdit(row)">编辑</el-button>
          <el-button link size="small" type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-empty v-if="!list.length && !loading" description="还没有自定义变量，点击右上角新增" />

    <div class="small muted mt16">
      变量名只允许大写字母、数字和下划线，且不能与内置变量（如 <code>BUILD_ID</code>、<code>IMAGE_TAG</code>）重名。仅项目管理员及以上可增删改。
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑变量' : '新增变量'" width="520px">
      <el-form label-width="80px">
        <el-form-item label="变量名">
          <el-input v-model="form.name" placeholder="例如 API_TOKEN" :disabled="editing" @input="form.name = form.name.toUpperCase()" />
          <div class="small muted mt8">输入时自动转为大写；只允许大写字母、数字、下划线，不能以数字开头；保存后不可修改名称。</div>
        </el-form-item>
        <el-form-item label="变量值">
          <el-input v-model="form.value" type="textarea" :rows="4" placeholder="变量在构建时替换的值" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.var-name { color: var(--brand); font-weight: 600; }
.var-value { color: var(--text); word-break: break-all; }
</style>
