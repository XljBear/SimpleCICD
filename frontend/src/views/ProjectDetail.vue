<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'
import type { Project } from '../types'
import MembersTab from '../components/MembersTab.vue'
import PipelineTab from '../components/PipelineTab.vue'
import BuildsTab from '../components/BuildsTab.vue'
import ServersTab from '../components/ServersTab.vue'
import RecordsTab from '../components/RecordsTab.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuth()
const id = Number(route.params.id)
const p = ref<Project | null>(null)
const tab = ref(String(route.query.tab || 'builds'))
const origin = computed(() => window.location.origin)

const settingsForm = reactive<Partial<Project>>({ image_name: '' })
const settingsSaving = ref(false)
function initSettingsForm() {
  if (!p.value) return
  settingsForm.image_name = p.value.image_name || ''
}
async function saveSettings() {
  if (!p.value) return
  settingsSaving.value = true
  try {
    await api.projects.save({ ...p.value, image_name: (settingsForm.image_name || '').trim() })
    ElMessage.success('项目设置已保存')
    await load()
  } catch (e: any) { ElMessage.error(e.message) }
  finally { settingsSaving.value = false }
}

const deployForm = reactive<Partial<Project>>({})
const deploySaving = ref(false)
function initDeployForm() {
  if (!p.value) return
  Object.assign(deployForm, {
    deploy_path: p.value.deploy_path || '',
    container_name: p.value.container_name || '',
    deploy_type: p.value.deploy_type || 'run',
    port_mappings: JSON.parse(JSON.stringify(p.value.port_mappings || [])),
    compose_file: p.value.compose_file || 'docker-compose.yml',
    compose_service: p.value.compose_service || '',
  })
}
const canManage = computed(() => auth.isAdmin || (p.value?.my_permission ?? -1) >= 2)
function addPort() {
  if (!deployForm.port_mappings) deployForm.port_mappings = []
  deployForm.port_mappings.push({ host_port: 0, container_port: 0, protocol: 'tcp' })
}
function removePort(i: number) { deployForm.port_mappings?.splice(i, 1) }
async function saveDeploy() {
  if (!p.value) return
  deploySaving.value = true
  try {
    await api.projects.save({ ...p.value, ...deployForm })
    ElMessage.success('部署配置已保存')
    await load()
  } catch (e: any) { ElMessage.error(e.message) }
  finally { deploySaving.value = false }
}

async function copyWebhook() {
  try { await navigator.clipboard.writeText(origin.value + '/api/webhook/' + id); ElMessage.success('Webhook 地址已复制') }
  catch { ElMessage.info(origin.value + '/api/webhook/' + id) }
}

async function load() {
  try { p.value = await api.projects.get(id); initDeployForm(); initSettingsForm() }
  catch (e: any) { ElMessage.error(e.message); router.push('/') }
}
onMounted(load)
</script>

<template>
  <div class="page" v-if="p">
    <div class="page-head">
      <div>
        <div class="row" style="gap:8px">
          <el-button text @click="router.push('/')">← 项目列表</el-button>
          <h1>{{ p.name }}</h1>
        </div>
        <div class="desc mono">{{ p.git_url }} · 分支 {{ p.branch }} · 镜像 {{ p.image_name }}</div>
      </div>
      <div class="row">
        <el-button size="small" @click="copyWebhook">复制 Webhook 地址</el-button>
      </div>
    </div>

    <el-tabs v-model="tab" class="card tabs">
      <el-tab-pane label="流水线" name="pipeline"><PipelineTab :project="p" @built="tab = 'builds'" /></el-tab-pane>
      <el-tab-pane label="构建记录" name="builds"><BuildsTab :project="p" /></el-tab-pane>
      <el-tab-pane label="部署配置" name="deploycfg">
        <el-alert type="info" :closable="false" class="mb16" title="这里的配置会应用到该项目的所有部署服务器：同一台服务器可属于多个项目，各自的部署目录和方式按项目区分。" />
        <el-form :model="deployForm" label-width="120px" style="max-width:760px">
          <el-form-item label="部署目录">
            <el-input v-model="deployForm.deploy_path" :disabled="!canManage" placeholder="/opt/cicd/myapp" />
            <div class="small muted mt8">镜像与版本清单会存放在服务器上此目录；留空则使用 /opt/cicd/项目名</div>
          </el-form-item>
          <el-form-item label="部署方式">
            <el-radio-group v-model="deployForm.deploy_type" :disabled="!canManage">
              <el-radio value="run">docker run</el-radio>
              <el-radio value="compose">docker compose</el-radio>
            </el-radio-group>
          </el-form-item>
          <template v-if="deployForm.deploy_type === 'run'">
            <el-form-item label="容器名称"><el-input v-model="deployForm.container_name" :disabled="!canManage" placeholder="留空则使用项目名" /></el-form-item>
            <el-form-item label="端口映射">
              <div v-for="(m, i) in deployForm.port_mappings" :key="i" class="row mb8" style="gap:6px">
                <el-input-number v-model="m.host_port" :min="0" :max="65535" size="small" placeholder="宿主机端口" controls-position="right" :disabled="!canManage" />
                <span>:</span>
                <el-input-number v-model="m.container_port" :min="0" :max="65535" size="small" placeholder="容器端口" controls-position="right" :disabled="!canManage" />
                <el-select v-model="m.protocol" size="small" style="width:80px" :disabled="!canManage">
                  <el-option label="tcp" value="tcp" /><el-option label="udp" value="udp" />
                </el-select>
                <el-button v-if="canManage" size="small" text type="danger" @click="removePort(i)">删除</el-button>
              </div>
              <el-button v-if="canManage" size="small" @click="addPort">+ 添加端口映射</el-button>
              <span class="small muted" style="margin-left:10px">不添加任何映射则不做端口发布</span>
            </el-form-item>
          </template>
          <template v-else>
            <el-alert type="info" :closable="false" class="mb8" title="在部署目录执行 docker compose up -d，并把镜像 tag 写入 .env（IMAGE_TAG），compose 文件可引用 ${IMAGE_TAG}。" />
            <el-form-item label="Compose 文件"><el-input v-model="deployForm.compose_file" :disabled="!canManage" placeholder="docker-compose.yml" /></el-form-item>
            <el-form-item label="服务名"><el-input v-model="deployForm.compose_service" :disabled="!canManage" placeholder="留空则更新全部服务" /></el-form-item>
          </template>
          <el-form-item v-if="canManage">
            <el-button type="primary" :loading="deploySaving" @click="saveDeploy">保存部署配置</el-button>
          </el-form-item>
        </el-form>
      </el-tab-pane>
      <el-tab-pane label="部署服务器" name="servers"><ServersTab :project="p" /></el-tab-pane>
      <el-tab-pane label="历史版本 / 回滚" name="records"><RecordsTab :project="p" /></el-tab-pane>
      <el-tab-pane label="成员与权限" name="members"><MembersTab :project="p" /></el-tab-pane>
      <el-tab-pane label="项目设置" name="settings">
        <el-form label-width="140px" style="max-width:760px">
          <el-form-item label="构建镜像名称">
            <el-input v-model="settingsForm.image_name" :disabled="!canManage" placeholder="留空则使用项目名" />
            <div class="small muted mt8">构建出的镜像 tag 形如 <code>镜像名:b{构建号}-{commit}</code>；留空默认使用项目名「{{ p.name }}」。</div>
          </el-form-item>
          <el-form-item v-if="canManage">
            <el-button type="primary" :loading="settingsSaving" @click="saveSettings">保存项目设置</el-button>
          </el-form-item>
        </el-form>
        <div class="settings mt16">
          <div><span>Webhook Secret</span><code class="mono">{{ p.webhook_secret || '未设置' }}</code></div>
          <div><span>Dockerfile</span><code class="mono">{{ p.dockerfile }}</code></div>
          <div><span>项目状态</span><code class="mono">{{ p.enabled ? '启用中' : '已停用（Webhook 不会触发构建）' }}</code></div>
          <div><span>SSH 私钥</span><code class="mono">{{ p.ssh_key_id ? '#' + p.ssh_key_id : '未使用' }}</code></div>
          <div><span>Webhook URL</span><code class="mono">{{ origin }}/api/webhook/{{ p.id }}</code></div>
          <div><span>支持格式</span><code class="mono">GitHub X-Hub-Signature-256 / GitLab X-Gitlab-Token / Gitee X-Gitee-Token / X-CICD-Token / body.secret</code></div>
        </div>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<style scoped>
.tabs { padding: 6px 20px 20px; }
.settings { display: grid; gap: 12px; padding: 8px 0; }
.settings > div { display: grid; grid-template-columns: 150px 1fr; align-items: center; gap: 12px; }
.settings span { color: var(--muted); font-size: 13px; }
.settings code { background: #f3f4f6; padding: 6px 10px; border-radius: 6px; word-break: break-all; }
</style>
