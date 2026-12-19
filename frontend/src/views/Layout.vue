<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores'
import { Folder, Key, User, Tools, Monitor, Box } from '@element-plus/icons-vue'

const auth = useAuth()
const router = useRouter()
const route = useRoute()
const appVersion = __APP_VERSION__
const title = computed(() => ({
  projects: '项目', project: '项目详情', keys: 'SSH 密钥', registries: '镜像仓库', users: '用户管理', maintenance: '系统维护', servers: '部署服务器', profile: '账号设置',
}[String(route.name)] || 'EasyCICD'))
// el-menu 的 router 模式把 index 当路径用；项目详情页也高亮「项目」
const activeMenu = computed(() => route.path.startsWith('/projects') ? '/' : route.path)

function logout() { auth.logout(); router.push('/login') }
</script>

<template>
  <el-container class="layout">
    <el-aside width="220px" class="aside">
      <div class="brand"><span class="mark">EasyCICD</span></div>
      <el-menu :default-active="activeMenu" router class="menu" background-color="transparent" text-color="#cbd5e1" active-text-color="#fff">
        <el-menu-item index="/"><el-icon><Folder /></el-icon><span>项目</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/keys"><el-icon><Key /></el-icon><span>SSH 密钥</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/registries"><el-icon><Box /></el-icon><span>镜像仓库</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/users"><el-icon><User /></el-icon><span>用户管理</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/servers"><el-icon><Monitor /></el-icon><span>部署服务器</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/maintenance"><el-icon><Tools /></el-icon><span>系统维护</span></el-menu-item>
      </el-menu>
      <div class="aside-foot small"><span class="ver-dot"></span>EasyCICD · v{{ appVersion }}</div>
    </el-aside>
    <el-container class="content-wrap">
      <el-header class="header">
        <div style="font-weight:600;font-size:15px">{{ title }}</div>
        <div class="row">
          <el-tag size="small" :type="auth.isAdmin ? 'danger' : 'info'">{{ auth.isAdmin ? '管理员' : '开发人员' }}</el-tag>
          <el-button size="small" text @click="router.push('/profile')">{{ auth.user?.username }}</el-button>
          <el-button size="small" text @click="logout">退出</el-button>
        </div>
      </el-header>
      <el-main class="main"><router-view /></el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
.layout { height: 100vh; overflow: hidden; }
.aside { background: #111827; display: flex; flex-direction: column; height: 100%; }
.brand { height: 60px; flex-shrink: 0; display: flex; align-items: center; color: #fff; padding: 0 20px; border-bottom: 1px solid #1f2937; }
.mark { font-size: 19px; font-weight: 800; letter-spacing: -.5px; color: #fff; }
.mark::first-letter { color: #60a5fa; }
.menu { border: none; flex: 1; min-height: 0; overflow-y: auto; padding-top: 10px; }
.menu .el-menu-item.is-active { background: #1e3a8a !important; }
.aside-foot { color: #64748b; padding: 16px 20px; line-height: 1.7; flex-shrink: 0; display: flex; align-items: center; gap: 7px; font-size: 12px; }
.ver-dot { width: 6px; height: 6px; border-radius: 50%; background: #22c55e; box-shadow: 0 0 0 3px rgba(34,197,94,0.15); flex-shrink: 0; }
.content-wrap { height: 100%; min-width: 0; display: flex; flex-direction: column; }
.header { background: #fff; border-bottom: 1px solid var(--border); display: flex; align-items: center; justify-content: space-between; height: 60px; flex-shrink: 0; padding: 0 24px; }
.main { padding: 0; background: var(--bg); flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; }
</style>
