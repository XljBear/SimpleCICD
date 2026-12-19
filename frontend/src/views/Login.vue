<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowLeft, Lock, Key } from '@element-plus/icons-vue'
import { useAuth } from '../stores'

const auth = useAuth()
const router = useRouter()
const form = ref({ username: '', password: '' })
const code = ref('')
const step = ref<'password' | '2fa'>('password')
const loading = ref(false)
const mode = ref<'totp' | 'recovery'>('totp')

async function submitPassword() {
  loading.value = true
  try {
    const need2FA = await auth.login(form.value.username, form.value.password)
    if (need2FA) {
      step.value = '2fa'
      code.value = ''
      mode.value = 'totp'
    } else {
      router.push('/')
    }
  } catch (e: any) {
    ElMessage.error(e.message || '登录失败')
  } finally { loading.value = false }
}

async function submit2FA() {
  if (!code.value.trim()) { ElMessage.warning(mode.value === 'totp' ? '请输入 6 位验证码' : '请输入恢复码'); return }
  loading.value = true
  try {
    await auth.login2FA(code.value.trim())
    router.push('/')
  } catch (e: any) {
    ElMessage.error(e.message || '验证失败')
  } finally { loading.value = false }
}

function switchMode(m: 'totp' | 'recovery') {
  mode.value = m
  code.value = ''
}

function back() {
  step.value = 'password'
  code.value = ''
  auth.pending2FA = ''
}
</script>

<template>
  <div class="login-page">
    <div class="login-card">
      <div class="logo">Easy<span>CICD</span></div>
      <h2>持续集成与部署平台</h2>

      <!-- 第一步：账号密码 -->
      <template v-if="step === 'password'">
        <p class="muted">登录以管理项目、流水线与发布</p>
        <el-form @submit.prevent="submitPassword" class="mt24" label-position="top">
          <el-form-item label="用户名">
            <el-input v-model="form.username" size="large" placeholder="请输入用户名" />
          </el-form-item>
          <el-form-item label="密码">
            <el-input v-model="form.password" type="password" show-password size="large" placeholder="请输入密码" @keyup.enter="submitPassword" />
          </el-form-item>
          <el-button type="primary" size="large" class="submit" :loading="loading" @click="submitPassword">登 录</el-button>
        </el-form>
      </template>

      <!-- 第二步：两步验证 -->
      <template v-else>
        <!-- 步骤指示 -->
        <div class="steps">
          <div class="step done"><span class="dot">✓</span><span>账号密码</span></div>
          <div class="step-line" />
          <div class="step current"><span class="dot">2</span><span>安全验证</span></div>
        </div>

        <!-- 安全徽章 -->
        <div class="security-badge">
          <el-icon><Lock /></el-icon>
        </div>
        <h3 class="verify-title">两步验证</h3>
        <p class="muted verify-sub">确认是你的操作，请输入验证码</p>

        <!-- 模式切换 -->
        <div class="mode-tabs">
          <button :class="['mode-tab', { active: mode === 'totp' }]" @click="switchMode('totp')">
            <el-icon><Lock /></el-icon>验证码
          </button>
          <button :class="['mode-tab', { active: mode === 'recovery' }]" @click="switchMode('recovery')">
            <el-icon><Key /></el-icon>恢复码
          </button>
        </div>

        <el-form @submit.prevent="submit2FA" class="verify-form">
          <el-input
            v-model="code"
            size="large"
            :class="['code-input', { recovery: mode === 'recovery' }]"
            :placeholder="mode === 'totp' ? '000000' : 'XXXX-XXXX-XXXX'"
            :maxlength="mode === 'totp' ? 6 : 14"
            @keyup.enter="submit2FA"
          />
          <div class="hint-box">
            <template v-if="mode === 'totp'">
              打开验证器 App 查看 6 位动态验证码，每 30 秒更新一次。
            </template>
            <template v-else>
              输入账号设置中保存的紧急恢复码，每个恢复码仅可使用一次。
            </template>
          </div>
          <el-button type="primary" size="large" class="submit" :loading="loading" @click="submit2FA">
            {{ mode === 'totp' ? '验 证 并 登 录' : '使用恢复码登录' }}
          </el-button>
        </el-form>

        <button class="back-link" @click="back">
          <el-icon><ArrowLeft /></el-icon>返回重新输入账号密码
        </button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.login-page { height: 100vh; overflow-y: auto; display: flex; align-items: center; justify-content: center;
  background: radial-gradient(circle at 20% 10%, #dbeafe, transparent 45%), linear-gradient(135deg,#f8fafc,#eef2ff); }
.login-card { width: 400px; background: #fff; border-radius: 16px; padding: 40px; box-shadow: 0 12px 40px rgba(30,58,138,.12); }
.logo { font-size: 28px; font-weight: 800; color: var(--brand); letter-spacing: -1px; }
.logo span { color: #1e3a8a; margin-left: 0.28em; }
h2 { margin: 10px 0 4px; font-size: 20px; }
.submit { width: 100%; }

/* 步骤指示 */
.steps { display: flex; align-items: center; justify-content: center; gap: 8px; margin: 24px 0 20px; }
.step { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--muted); }
.step .dot { width: 20px; height: 20px; border-radius: 50%; display: inline-flex; align-items: center; justify-content: center;
  font-size: 11px; font-weight: 700; }
.step.done { color: #16a34a; }
.step.done .dot { background: #dcfce7; color: #16a34a; }
.step.current { color: var(--brand); font-weight: 600; }
.step.current .dot { background: var(--brand); color: #fff; }
.step-line { width: 40px; height: 2px; background: var(--border); }

/* 安全徽章 */
.security-badge { width: 64px; height: 64px; margin: 0 auto 16px; border-radius: 50%;
  background: linear-gradient(135deg, #eff6ff, #dbeafe); display: flex; align-items: center; justify-content: center;
  color: var(--brand); font-size: 28px; box-shadow: 0 4px 16px rgba(37,99,235,.12); }
.verify-title { margin: 0 0 4px; font-size: 20px; text-align: center; }
.verify-sub { text-align: center; margin: 0 0 20px; }

/* 模式切换 */
.mode-tabs { display: flex; gap: 6px; padding: 4px; background: #f1f5f9; border-radius: 10px; margin-bottom: 16px; }
.mode-tab { flex: 1; display: flex; align-items: center; justify-content: center; gap: 6px;
  padding: 8px; border: none; background: transparent; border-radius: 7px; cursor: pointer;
  font-size: 13px; color: var(--muted); transition: .15s; }
.mode-tab:hover { color: var(--text); }
.mode-tab.active { background: #fff; color: var(--brand); font-weight: 600; box-shadow: 0 1px 4px rgba(15,23,42,.08); }

/* 验证码输入 */
.verify-form :deep(.code-input .el-input__wrapper) { text-align: center; }
.verify-form :deep(.code-input .el-input__inner) { text-align: center; font-size: 22px; font-weight: 600;
  letter-spacing: 8px; color: var(--text); }
.verify-form :deep(.code-input.recovery .el-input__inner) { font-size: 16px; letter-spacing: 2px; }
.hint-box { margin: 12px 0 20px; padding: 12px 14px; border-radius: 8px; background: #f8fafc;
  border: 1px solid var(--border); font-size: 12px; line-height: 1.6; color: var(--muted); }

/* 返回链接 */
.back-link { display: flex; align-items: center; justify-content: center; gap: 4px;
  width: 100%; margin-top: 16px; padding: 4px; border: none; background: transparent;
  color: var(--muted); font-size: 13px; cursor: pointer; transition: .15s; }
.back-link:hover { color: var(--brand); }
</style>
