<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import type { SSHKey } from '../types'

const list = ref<SSHKey[]>([])
const genName = ref('')
const manual = reactive({ name: '', private_key: '', public_key: '' })
const showManual = ref(false)
const detail = ref<SSHKey | null>(null)
const generated = ref<SSHKey | null>(null)

async function load() { list.value = await api.keys.list() }
async function generate() {
  try {
    const k = await api.keys.generate(genName.value || 'cicd-key')
    generated.value = k
    ElMessage.success(`密钥「${k.name}」已生成并保存（#${k.id}），请复制公钥配置到 Git / 目标服务器`)
    genName.value = ''; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function saveManual() {
  if (!manual.name || !manual.private_key) { ElMessage.warning('名称和私钥必填'); return }
  try {
    await api.keys.create({ name: manual.name, private_key: manual.private_key, public_key: manual.public_key })
    ElMessage.success('已保存'); manual.name = ''; manual.private_key = ''; manual.public_key = ''
    showManual.value = false; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
const renameTarget = ref<SSHKey | null>(null)
const renameName = ref('')
function openRename(k: SSHKey) { renameTarget.value = k; renameName.value = k.name }
async function saveRename() {
  if (!renameTarget.value || !renameName.value.trim()) { ElMessage.warning('名称不能为空'); return }
  try {
    await api.keys.rename(renameTarget.value.id, renameName.value.trim())
    ElMessage.success('名称已更新'); renameTarget.value = null; load()
  } catch (e: any) { ElMessage.error(e.message) }
}
async function remove(k: SSHKey) {
  await ElMessageBox.confirm(`删除密钥「${k.name}」？使用它的项目与服务器将无法正常连接。`, '警告', { type: 'warning' })
  await api.keys.remove(k.id); ElMessage.success('已删除'); load()
}
async function copy(text: string) {
  try { await navigator.clipboard.writeText(text); ElMessage.success('已复制') } catch { ElMessage.error('复制失败') }
}
onMounted(load)
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div><h1>SSH 密钥</h1><div class="desc">用于拉取 Git 源码和连接部署服务器</div></div>
      <div class="row">
        <el-input v-model="genName" size="default" placeholder="密钥名称" style="width:160px" />
        <el-button type="primary" @click="generate">生成 ed25519 密钥</el-button>
        <el-button @click="showManual = true">粘贴已有私钥</el-button>
      </div>
    </div>

    <el-alert v-if="generated" type="success" class="mb16" :closable="false">
      <template #title>密钥已保存到密钥列表（#{{ generated.id }}）。请将公钥配置到 Git 仓库的 Deploy Key 与目标服务器的 authorized_keys。</template>
      <div class="mt8">
        <div class="spread mb8"><b class="small">公钥</b><el-button size="small" text @click="copy(generated!.public_key)">复制</el-button></div>
        <div class="log-box" style="max-height:100px">{{ generated.public_key }}</div>
        <div class="spread mt16 mb8"><b class="small">私钥</b><el-button size="small" text @click="copy(generated!.private_key)">复制</el-button></div>
        <div class="log-box" style="max-height:140px">{{ generated.private_key }}</div>
      </div>
    </el-alert>

    <div class="card">
      <el-table :data="list" stripe size="small">
        <el-table-column label="#" width="60" prop="id" />
        <el-table-column label="名称" prop="name" min-width="150" />
        <el-table-column label="公钥" min-width="260">
          <template #default="{ row }"><span class="mono small">{{ row.public_key?.slice(0, 45) || '-' }}...</span></template>
        </el-table-column>
        <el-table-column label="创建时间" width="180" prop="created_at" />
        <el-table-column label="操作" width="220">
          <template #default="{ row }">
            <el-button link size="small" @click="detail = row">查看</el-button>
            <el-button link size="small" @click="openRename(row)">重命名</el-button>
            <el-button link size="small" type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!list.length" description="还没有密钥，可点击上方生成或粘贴" />
    </div>

    <el-dialog v-model="showManual" title="粘贴已有 SSH 私钥" width="600px">
      <el-form label-width="90px">
        <el-form-item label="名称"><el-input v-model="manual.name" placeholder="例如 github-deploy" /></el-form-item>
        <el-form-item label="私钥"><el-input v-model="manual.private_key" type="textarea" :rows="8" class="mono" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" /></el-form-item>
        <el-form-item label="公钥"><el-input v-model="manual.public_key" type="textarea" :rows="3" class="mono" placeholder="ssh-ed25519 AAAA..." /></el-form-item>
      </el-form>
      <template #footer><el-button @click="showManual = false">取消</el-button><el-button type="primary" @click="saveManual">保存</el-button></template>
    </el-dialog>

    <el-dialog :model-value="renameTarget !== null" title="重命名密钥" width="420px" @close="renameTarget = null">
      <el-form label-width="80px"><el-form-item label="名称"><el-input v-model="renameName" @keyup.enter="saveRename" /></el-form-item></el-form>
      <template #footer><el-button @click="renameTarget = null">取消</el-button><el-button type="primary" @click="saveRename">保存</el-button></template>
    </el-dialog>

    <el-dialog :model-value="!!detail" title="密钥详情" width="700px" @close="detail = null">
      <template v-if="detail">
        <p class="small muted">{{ detail.name }} · 创建于 {{ detail.created_at }}</p>
        <div class="spread mb8"><b class="small">公钥（可配置到 Git / 服务器）</b><el-button size="small" text @click="copy(detail!.public_key)">复制</el-button></div>
        <div class="log-box">{{ detail.public_key }}</div>
        <div class="spread mt16 mb8"><b class="small">私钥</b><el-button size="small" text @click="copy(detail!.private_key)">复制</el-button></div>
        <div class="log-box">{{ detail.private_key }}</div>
      </template>
    </el-dialog>
  </div>
</template>
