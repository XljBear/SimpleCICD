<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuth } from '../stores'

const auth = useAuth()
const router = useRouter()
const form = ref({ username: 'admin', password: 'admin123' })
const loading = ref(false)

async function submit() {
  loading.value = true
  try {
    await auth.login(form.value.username, form.value.password)
    router.push('/')
  } catch (e: any) {
    ElMessage.error(e.message || '登录失败')
  } finally { loading.value = false }
}
</script>

<template>
  <div class="login-page">
    <div class="login-card">
      <div class="logo">CI<span>/</span>CD</div>
      <h2>持续集成与部署平台</h2>
      <p class="muted">登录以管理项目、流水线与发布</p>
      <el-form @submit.prevent="submit" class="mt24" label-position="top">
        <el-form-item label="用户名">
          <el-input v-model="form.username" size="large" placeholder="请输入用户名" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="form.password" type="password" show-password size="large" placeholder="请输入密码" @keyup.enter="submit" />
        </el-form-item>
        <el-button type="primary" size="large" class="submit" :loading="loading" @click="submit">登 录</el-button>
      </el-form>
      <p class="small muted mt16">默认账号 admin / admin123（首次部署后请修改）</p>
    </div>
  </div>
</template>

<style scoped>
.login-page { min-height: 100vh; display: flex; align-items: center; justify-content: center;
  background: radial-gradient(circle at 20% 10%, #dbeafe, transparent 45%), linear-gradient(135deg,#f8fafc,#eef2ff); }
.login-card { width: 400px; background: #fff; border-radius: 16px; padding: 40px; box-shadow: 0 12px 40px rgba(30,58,138,.12); }
.logo { font-size: 30px; font-weight: 800; color: var(--brand); letter-spacing: -1px; }
.logo span { color: #94a3b8; }
h2 { margin: 10px 0 4px; font-size: 20px; }
.submit { width: 100%; }
</style>
