<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { User, Lock, Key, CircleCheck, Check } from '@element-plus/icons-vue'
import { api } from '../api'
import { useAuth } from '../stores'
import type { TwoFAStatus, TwoFASetup } from '../types'

const auth = useAuth()
const saving = ref(false)
const form = reactive({ username: '', oldPassword: '', password: '', confirm: '' })

const changed = computed(() =>
  form.username.trim() !== (auth.user?.username || '') || !!form.password,
)

// ---- 两步验证 ----
const status = ref<TwoFAStatus>({ enabled: false, recovery_left: 0 })
const setup = ref<TwoFASetup | null>(null)
const setupPassword = ref('')
const enableCode = ref('')
const disableCode = ref('')
const disablePassword = ref('')
const newRecoveryCodes = ref<string[]>([])
const busy = ref(false)

async function load2FA() {
  try { status.value = await api.twoFA.status() }
  catch (e: any) { ElMessage.error(e.message) }
}
onMounted(() => { form.username = auth.user?.username || ''; load2FA() })

async function copy(text: string) {
  try { await navigator.clipboard.writeText(text); ElMessage.success('已复制') }
  catch { ElMessage.info('请手动复制') }
}

async function startSetup() {
  if (!setupPassword.value) { ElMessage.warning('请输入当前密码'); return }
  busy.value = true
  try {
    setup.value = await api.twoFA.setup(setupPassword.value)
    setupPassword.value = ''
    ElMessage.success('密钥已生成，请用验证器 App 添加后输入验证码确认')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { busy.value = false }
}

async function confirmEnable() {
  if (!enableCode.value.trim()) { ElMessage.warning('请输入验证器上的 6 位验证码'); return }
  busy.value = true
  try {
    const r = await api.twoFA.enable(enableCode.value.trim())
    newRecoveryCodes.value = r.recovery_codes
    setup.value = null
    enableCode.value = ''
    await load2FA()
    ElMessage.success('两步验证已开启')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { busy.value = false }
}

async function disable2FA() {
  if (!disablePassword.value || !disableCode.value.trim()) {
    ElMessage.warning('请输入当前密码和验证码（或恢复码）'); return
  }
  try {
    await ElMessageBox.confirm('关闭后登录将不再需要两步验证，确定关闭？', '提示', { type: 'warning' })
  } catch { return }
  busy.value = true
  try {
    await api.twoFA.disable(disablePassword.value, disableCode.value.trim())
    disablePassword.value = ''
    disableCode.value = ''
    await load2FA()
    ElMessage.success('两步验证已关闭')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { busy.value = false }
}

async function regenerate() {
  if (!disablePassword.value || !disableCode.value.trim()) {
    ElMessage.warning('请输入当前密码和验证码（或恢复码）'); return
  }
  try {
    await ElMessageBox.confirm('重新生成后，之前保存的所有恢复码将立即失效。确定继续？', '提示', { type: 'warning' })
  } catch { return }
  busy.value = true
  try {
    const r = await api.twoFA.regenerate(disablePassword.value, disableCode.value.trim())
    newRecoveryCodes.value = r.recovery_codes
    disableCode.value = ''
    disablePassword.value = ''
    await load2FA()
    ElMessage.success('恢复码已重新生成')
  } catch (e: any) { ElMessage.error(e.message) }
  finally { busy.value = false }
}

async function save() {
  if (!auth.user) return
  if (!changed.value) { ElMessage.warning('没有需要修改的内容'); return }
  if (!form.oldPassword) { ElMessage.warning('请输入当前密码'); return }
  if (form.password && form.password.length < 6) { ElMessage.warning('新密码至少 6 位'); return }
  if (form.password !== form.confirm) { ElMessage.warning('两次输入的新密码不一致'); return }

  saving.value = true
  try {
    const username = form.username.trim()
    const user = await api.users.update(auth.user.id, {
      username: username === auth.user.username ? undefined : username,
      password: form.password || undefined,
      old_password: form.oldPassword,
    })
    auth.user = user
    form.oldPassword = ''
    form.password = ''
    form.confirm = ''
    ElMessage.success('账号已更新')
  } catch (e: any) {
    ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>账号设置</h1>
        <div class="desc">管理你的账号信息与登录安全</div>
      </div>
    </div>

    <div class="settings-wrap">
      <!-- 账号信息 -->
      <div class="card settings-card">
        <div class="card-head">
          <div class="head-icon"><el-icon><User /></el-icon></div>
          <div class="head-text">
            <h3>账号信息</h3>
            <p>修改登录账号名与密码</p>
          </div>
          <el-tag size="small" type="info" class="head-tag">{{ auth.user?.username }}</el-tag>
        </div>
        <div class="card-body">
          <el-form label-width="100px">
            <el-form-item label="新账号名">
              <el-input v-model="form.username" placeholder="留空表示不修改账号名" />
            </el-form-item>
            <el-form-item label="当前密码">
              <el-input v-model="form.oldPassword" type="password" show-password placeholder="修改账号名或密码都需要验证" />
            </el-form-item>
            <el-form-item label="新密码">
              <el-input v-model="form.password" type="password" show-password placeholder="不填表示不修改密码" />
            </el-form-item>
            <el-form-item label="确认新密码">
              <el-input v-model="form.confirm" type="password" show-password placeholder="再次输入新密码" />
            </el-form-item>
          </el-form>
          <div class="form-foot">
            <span class="small muted">修改成功后当前会话会继续保留</span>
            <el-button type="primary" :loading="saving" :disabled="!changed" @click="save">保存修改</el-button>
          </div>
        </div>
      </div>

      <!-- 两步验证 -->
      <div class="card settings-card">
        <div class="card-head">
          <div class="head-icon shield"><el-icon><CircleCheck /></el-icon></div>
          <div class="head-text">
            <h3>两步验证</h3>
            <p>为登录增加一层动态验证码保护</p>
          </div>
          <div :class="['status-pill', status.enabled ? 'on' : 'off']">
            <el-icon><component :is="status.enabled ? Check : Lock" /></el-icon>
            {{ status.enabled ? '已开启' : '未开启' }}
          </div>
        </div>
        <div class="card-body">
          <!-- 未开启：设置流程 -->
          <template v-if="!status.enabled">
            <div v-if="!setup" class="intro-block">
              <div class="intro-icon"><el-icon><Lock /></el-icon></div>
              <div class="intro-text">
                <b>尚未开启两步验证</b>
                <span>开启后，登录除密码外还需验证器 App 生成的 6 位动态验证码，大幅提升账号安全性。</span>
              </div>
              <div class="setup-row">
                <el-input v-model="setupPassword" type="password" show-password placeholder="输入当前密码以开始设置" style="max-width:260px" />
                <el-button type="primary" :loading="busy" @click="startSetup">开始设置</el-button>
              </div>
            </div>
            <div v-else class="setup-block">
              <el-alert type="warning" :closable="false" title="请用验证器 App（Google Authenticator、Microsoft Authenticator、1Password 等）扫描下方配置 URI 或手动输入密钥，然后输入 6 位验证码确认启用。" show-icon />
              <div class="kv mt16">
                <span class="k">密钥</span>
                <code class="v mono">{{ setup.secret }}</code>
                <el-button link type="primary" size="small" @click="copy(setup.secret)">复制</el-button>
              </div>
              <div class="kv">
                <span class="k">配置 URI</span>
                <code class="v mono wrap">{{ setup.uri }}</code>
                <el-button link type="primary" size="small" @click="copy(setup.uri)">复制</el-button>
              </div>
              <div class="setup-row mt16">
                <el-input v-model="enableCode" placeholder="验证器上的 6 位验证码" style="max-width:220px" maxlength="6" />
                <el-button type="primary" :loading="busy" @click="confirmEnable">确认启用</el-button>
                <el-button @click="setup = null">取消</el-button>
              </div>
            </div>
          </template>

          <!-- 已开启：状态与管理 -->
          <template v-else>
            <div class="enabled-status">
              <div class="stat-item">
                <div class="stat-num">{{ status.recovery_left }}</div>
                <div class="stat-label">个可用恢复码</div>
              </div>
              <div class="stat-desc">
                <b>账号已受保护</b>
                <span>登录时需输入验证器动态验证码；验证器丢失时可用紧急恢复码登录。</span>
              </div>
            </div>
            <div class="manage-row mt16">
              <el-input v-model="disablePassword" type="password" show-password placeholder="当前密码" style="max-width:190px" />
              <el-input v-model="disableCode" placeholder="验证码或恢复码" style="max-width:210px" />
              <el-button :loading="busy" @click="regenerate"><el-icon style="margin-right:4px"><Key /></el-icon>重新生成恢复码</el-button>
              <el-button type="danger" plain :loading="busy" @click="disable2FA">关闭</el-button>
            </div>
            <div class="small muted mt8">重新生成恢复码或关闭两步验证，都需要当前密码 + 验证码（也可使用一个恢复码）。</div>
          </template>

          <!-- 恢复码展示 -->
          <div v-if="newRecoveryCodes.length" class="recovery-box mt16">
            <el-alert type="error" :closable="false" title="请立即保存以下恢复码！它们只显示这一次，每个仅可使用一次。" show-icon />
            <div class="code-grid mt16">
              <code v-for="c in newRecoveryCodes" :key="c" class="mono">{{ c }}</code>
            </div>
            <div class="row mt12">
              <el-button size="small" @click="copy(newRecoveryCodes.join('\n'))">复制全部</el-button>
              <el-button size="small" @click="newRecoveryCodes = []">我已保存，隐藏</el-button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings-wrap { max-width: 760px; }
.settings-card { padding: 0; overflow: hidden; }

/* 卡片头部 */
.card-head { display: flex; align-items: center; gap: 14px; padding: 20px 24px; border-bottom: 1px solid var(--border);
  background: linear-gradient(180deg, #fbfcfe, #fff); }
.head-icon { width: 42px; height: 42px; border-radius: 11px; display: flex; align-items: center; justify-content: center;
  background: linear-gradient(135deg, #eff6ff, #dbeafe); color: var(--brand); font-size: 20px; flex-shrink: 0; }
.head-icon.shield { background: linear-gradient(135deg, #ecfdf5, #d1fae5); color: #059669; }
.head-text { flex: 1; min-width: 0; }
.head-text h3 { margin: 0 0 3px; font-size: 16px; color: var(--text); }
.head-text p { margin: 0; font-size: 12px; color: var(--muted); }
.head-tag { flex-shrink: 0; }
.status-pill { display: inline-flex; align-items: center; gap: 5px; padding: 5px 12px; border-radius: 999px;
  font-size: 12px; font-weight: 600; flex-shrink: 0; }
.status-pill.on { background: #dcfce7; color: #15803d; }
.status-pill.off { background: #f1f5f9; color: var(--muted); }

/* 卡片主体 */
.card-body { padding: 24px; }
.form-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px;
  border-top: 1px solid var(--border); padding-top: 18px; margin-top: 4px; }

/* 未开启引导 */
.intro-block { padding: 18px; border-radius: 12px; background: #f8fafc; border: 1px solid var(--border); }
.intro-block .intro-icon { width: 40px; height: 40px; border-radius: 10px; background: #fff; border: 1px solid var(--border);
  display: flex; align-items: center; justify-content: center; color: var(--muted); font-size: 20px; margin-bottom: 12px; }
.intro-text { display: flex; flex-direction: column; gap: 4px; margin-bottom: 16px; }
.intro-text b { font-size: 14px; color: var(--text); }
.intro-text span { font-size: 13px; color: var(--muted); line-height: 1.6; }
.setup-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }

/* 已开启状态 */
.enabled-status { display: flex; align-items: center; gap: 20px; padding: 18px; border-radius: 12px;
  background: linear-gradient(135deg, #f0fdf4, #f8fafc); border: 1px solid #dcfce7; }
.stat-item { text-align: center; padding-right: 20px; border-right: 1px solid #dcfce7; flex-shrink: 0; }
.stat-num { font-size: 30px; font-weight: 700; color: #15803d; line-height: 1; }
.stat-label { font-size: 12px; color: #16a34a; margin-top: 6px; }
.stat-desc { display: flex; flex-direction: column; gap: 5px; }
.stat-desc b { font-size: 14px; color: var(--text); }
.stat-desc span { font-size: 13px; color: var(--muted); line-height: 1.6; }
.manage-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }

/* 键值对 */
.kv { display: flex; align-items: center; gap: 10px; padding: 10px 0; border-bottom: 1px solid var(--border); }
.kv .k { width: 80px; color: var(--muted); font-size: 13px; flex-shrink: 0; }
.kv .v { flex: 1; font-size: 13px; }
.kv .v.wrap { word-break: break-all; }

/* 恢复码 */
.recovery-box { padding: 18px; border-radius: 12px; background: #fffbeb; border: 1px solid #fde68a; }
.code-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px 16px; }
.code-grid code { background: #fff; padding: 9px 12px; border-radius: 7px; font-size: 14px; color: #92400e;
  border: 1px solid #fde68a; text-align: center; letter-spacing: 1px; }
.mt12 { margin-top: 12px; }
</style>
