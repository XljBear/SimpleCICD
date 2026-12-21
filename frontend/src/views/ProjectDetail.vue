<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Setting, Link, CopyDocument, View, Hide, ArrowRight, Box, Share, Document, Refresh } from '@element-plus/icons-vue'
import { api } from '../api'
import { useAuth } from '../stores'
import type { Project } from '../types'
import MembersTab from '../components/MembersTab.vue'
import ImagesTab from '../components/ImagesTab.vue'
import VariablesTab from '../components/VariablesTab.vue'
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

async function copyText(text: string, label: string) {
  try { await navigator.clipboard.writeText(text); ElMessage.success(label + '已复制') }
  catch { ElMessage.info('请手动复制：' + text) }
}

const webhookUrl = computed(() => origin.value + '/api/webhook/' + id)
const secretVisible = ref(false)
const resettingSecret = ref(false)
async function resetWebhookSecret() {
  try {
    await ElMessageBox.confirm(
      '重置后旧 Secret 会立即失效，所有使用该 Secret 的 Webhook 都将停止触发构建。你需要同步更新 Git 平台（GitHub / GitLab / Gitee）中的 Webhook Secret 配置。',
      '重置 Webhook Secret',
      { type: 'warning', confirmButtonText: '确认重置', cancelButtonText: '取消', confirmButtonClass: 'el-button--danger' },
    )
  } catch { return }
  resettingSecret.value = true
  try {
    const r = await api.projects.resetWebhookSecret(id)
    if (p.value) p.value.webhook_secret = r.webhook_secret
    secretVisible.value = true
    ElMessage.success('已生成新 Secret，请尽快更新 Git 平台的 Webhook 配置')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { resettingSecret.value = false }
}
const webhookFormats = [
  { name: 'GitHub', value: 'X-Hub-Signature-256' },
  { name: 'GitLab', value: 'X-Gitlab-Token' },
  { name: 'Gitee', value: 'X-Gitee-Token' },
  { name: '通用', value: 'X-CICD-Token' },
  { name: '请求体', value: 'body.secret' },
]

async function load() {
  try { p.value = await api.projects.get(id); initDeployForm(); initSettingsForm() }
  catch (e: any) { ElMessage.error(e.message); router.push('/') }
}
onMounted(load)
</script>

<template>
  <div class="page" v-if="p">
    <div class="detail-hero">
      <div class="detail-hero-main">
        <nav class="crumb">
          <button class="crumb-link" @click="router.push('/')">项目</button>
          <el-icon class="crumb-sep"><ArrowRight /></el-icon>
          <span class="crumb-current">{{ p.name }}</span>
        </nav>
        <div class="detail-title-row">
          <h1>{{ p.name }}</h1>
          <span class="badge" :class="p.enabled ? 'success' : 'queued'">{{ p.enabled ? '启用中' : '已停用' }}</span>
        </div>
        <div class="detail-meta">
          <span class="meta-chip"><el-icon><Link /></el-icon><code class="mono">{{ p.git_url }}</code></span>
          <span class="meta-chip"><el-icon><Share /></el-icon><span>{{ p.branch }}</span></span>
          <span class="meta-chip"><el-icon><Box /></el-icon><span>{{ p.image_name }}</span></span>
        </div>
      </div>
      <div class="detail-hero-actions">
        <el-button @click="copyWebhook"><el-icon style="margin-right:4px"><Document /></el-icon>复制 Webhook 地址</el-button>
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
      <el-tab-pane label="构建变量" name="variables"><VariablesTab :project="p" /></el-tab-pane>
      <el-tab-pane label="本地镜像" name="images"><ImagesTab :project="p" /></el-tab-pane>
      <el-tab-pane label="历史版本 / 回滚" name="records"><RecordsTab :project="p" /></el-tab-pane>
      <el-tab-pane label="成员与权限" name="members"><MembersTab :project="p" /></el-tab-pane>
      <el-tab-pane label="项目设置" name="settings">
        <div class="settings-page">
          <!-- 基础配置 -->
          <section class="set-card">
            <div class="set-card-head">
              <div class="set-icon set-icon--blue"><el-icon><Setting /></el-icon></div>
              <div class="set-card-head-text">
                <h3>基础配置</h3>
                <p>镜像命名规则与项目标识</p>
              </div>
            </div>
            <div class="set-card-body">
              <el-form label-width="130px">
                <el-form-item label="构建镜像名称">
                  <el-input v-model="settingsForm.image_name" :disabled="!canManage" placeholder="留空则使用项目名" />
                  <div class="small muted mt8">构建出的镜像 tag 形如 <code>镜像名:b{构建号}-{commit}</code>；留空默认使用项目名「{{ p.name }}」。</div>
                </el-form-item>
                <el-form-item v-if="canManage">
                  <el-button type="primary" :loading="settingsSaving" @click="saveSettings">保存项目设置</el-button>
                </el-form-item>
              </el-form>
            </div>
          </section>

          <!-- Webhook 配置 -->
          <section class="set-card">
            <div class="set-card-head">
              <div class="set-icon set-icon--purple"><el-icon><Link /></el-icon></div>
              <div class="set-card-head-text">
                <h3>Webhook 配置</h3>
                <p>推送代码到目标分支时自动触发构建</p>
              </div>
            </div>
            <div class="set-card-body">
              <div class="set-field">
                <div class="set-field-label">Webhook URL</div>
                <div class="set-value">
                  <code class="mono">{{ webhookUrl }}</code>
                  <el-button size="small" text circle title="复制地址" @click="copyText(webhookUrl, 'Webhook 地址')"><el-icon><CopyDocument /></el-icon></el-button>
                </div>
              </div>
              <div class="set-field">
                <div class="set-field-label">Webhook Secret</div>
                <div class="set-value">
                  <code class="mono">{{ secretVisible ? (p.webhook_secret || '未设置') : (p.webhook_secret ? '••••••••••••••••••••••••' : '未设置') }}</code>
                  <el-button size="small" text circle :title="secretVisible ? '隐藏' : '显示'" @click="secretVisible = !secretVisible">
                    <el-icon><View v-if="!secretVisible" /><Hide v-else /></el-icon>
                  </el-button>
                  <el-button size="small" text circle title="复制 Secret" @click="copyText(p.webhook_secret, 'Webhook Secret')"><el-icon><CopyDocument /></el-icon></el-button>
                  <el-button v-if="canManage" size="small" text type="danger" :loading="resettingSecret" title="重置 Secret" @click="resetWebhookSecret">
                    <el-icon style="margin-right:3px"><Refresh /></el-icon>重置
                  </el-button>
                </div>
              </div>
              <div class="set-field">
                <div class="set-field-label">支持的签名格式</div>
                <div class="set-formats">
                  <span v-for="f in webhookFormats" :key="f.value" class="set-format">
                    <b>{{ f.name }}</b><code class="mono">{{ f.value }}</code>
                  </span>
                </div>
                <div class="small muted mt8">任一格式校验通过即接受请求；仅处理目标分支的 Push 事件，相同 commit 自动去重。</div>
              </div>
            </div>
          </section>
        </div>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<style scoped>
/* 项目详情头部 */
.detail-hero { display: flex; align-items: flex-start; justify-content: space-between; gap: 20px;
  background: #fff; border: 1px solid var(--border); border-radius: 14px; padding: 20px 24px; margin-bottom: 18px; }
.detail-hero-main { min-width: 0; }
.crumb { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; font-size: 12.5px; }
.crumb-link { border: 0; background: none; padding: 0; color: var(--muted); font-size: 12.5px; cursor: pointer; transition: color .15s; }
.crumb-link:hover { color: var(--brand); }
.crumb-sep { color: #cbd5e1; font-size: 12px; }
.crumb-current { color: #475569; font-weight: 600; }
.detail-title-row { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; }
.detail-title-row h1 { font-size: 24px; margin: 0; font-weight: 700; color: #0f172a; }
.detail-meta { display: flex; flex-wrap: wrap; gap: 8px; }
.meta-chip { display: inline-flex; align-items: center; gap: 6px; padding: 5px 11px; border: 1px solid var(--border);
  border-radius: 20px; background: #f8fafc; color: #475569; font-size: 12px; }
.meta-chip .el-icon { color: #94a3b8; font-size: 13px; }
.meta-chip code { font-size: 11.5px; color: #334155; }
.detail-hero-actions { flex: 0 0 auto; padding-top: 2px; }

.tabs { padding: 6px 20px 20px; }

/* 项目设置 */
.settings-page { display: grid; gap: 18px; max-width: 900px; padding: 4px 0; }
.set-card { border: 1px solid var(--border); border-radius: 14px; overflow: hidden; background: #fff; }
.set-card-head { display: flex; align-items: center; gap: 14px; padding: 18px 22px; border-bottom: 1px solid var(--border);
  background: linear-gradient(135deg, #fbfcff, #f8fafc); }
.set-icon { width: 42px; height: 42px; flex: 0 0 42px; border-radius: 11px; color: #fff; display: flex; align-items: center; justify-content: center; font-size: 20px; }
.set-icon--blue { background: linear-gradient(135deg, #60a5fa, #2563eb); }
.set-icon--purple { background: linear-gradient(135deg, #a78bfa, #7c3aed); }
.set-card-head-text h3 { margin: 0; font-size: 16px; font-weight: 700; color: #0f172a; }
.set-card-head-text p { margin: 3px 0 0; font-size: 12px; color: var(--muted); }
.set-card-body { padding: 20px 22px; }

.set-field { margin-bottom: 18px; }
.set-field:last-child { margin-bottom: 0; }
.set-field-label { font-size: 13px; font-weight: 600; color: #374151; margin-bottom: 8px; }
.set-value { display: flex; align-items: center; gap: 6px; background: #f8fafc; border: 1px solid var(--border);
  border-radius: 9px; padding: 9px 12px; }
.set-value code { flex: 1; min-width: 0; font-size: 12.5px; color: #0f172a; word-break: break-all; line-height: 1.5; }

.set-formats { display: flex; flex-wrap: wrap; gap: 8px; }
.set-format { display: inline-flex; align-items: center; gap: 6px; padding: 6px 11px; border: 1px solid var(--border);
  border-radius: 8px; background: #fff; }
.set-format b { font-size: 12px; color: var(--brand); }
.set-format code { font-size: 11.5px; color: #475569; }
</style>
