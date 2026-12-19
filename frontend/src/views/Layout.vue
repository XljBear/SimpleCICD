<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores'
import { Folder, Key, User, Tools, Monitor, Box } from '@element-plus/icons-vue'

const auth = useAuth()
const router = useRouter()
const route = useRoute()
const title = computed(() => ({
  projects: '项目', project: '项目详情', keys: 'SSH 密钥', registries: '镜像仓库', users: '用户管理', maintenance: '系统维护', servers: '部署服务器', profile: '账号设置',
}[String(route.name)] || 'CI/CD'))
// el-menu 的 router 模式把 index 当路径用；项目详情页也高亮「项目」
const activeMenu = computed(() => route.path.startsWith('/projects') ? '/' : route.path)

function logout() { auth.logout(); router.push('/login') }
</script>

<template>
  <el-container class="layout">
    <el-aside width="220px" class="aside">
      <div class="brand"><span class="mark">CI/CD</span><span>控制台</span></div>
      <el-menu :default-active="activeMenu" router class="menu" background-color="transparent" text-color="#cbd5e1" active-text-color="#fff">
        <el-menu-item index="/"><el-icon><Folder /></el-icon><span>项目</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/keys"><el-icon><Key /></el-icon><span>SSH 密钥</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/registries"><el-icon><Box /></el-icon><span>镜像仓库</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/users"><el-icon><User /></el-icon><span>用户管理</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/servers"><el-icon><Monitor /></el-icon><span>部署服务器</span></el-menu-item>
        <el-menu-item v-if="auth.isAdmin" index="/maintenance"><el-icon><Tools /></el-icon><span>系统维护</span></el-menu-item>
      </el-menu>
      <div class="aside-foot small">自托管 CI/CD</div>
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
.brand { height: 60px; flex-shrink: 0; display: flex; align-items: center; gap: 10px; color: #fff; padding: 0 20px; font-weight: 600; border-bottom: 1px solid #1f2937; }
.mark { background: var(--brand); border-radius: 6px; padding: 4px 7px; font-size: 12px; font-weight: 800; }
.menu { border: none; flex: 1; min-height: 0; overflow-y: auto; padding-top: 10px; }
.menu .el-menu-item.is-active { background: #1e3a8a !important; }
.aside-foot { color: #64748b; padding: 16px 20px; line-height: 1.7; flex-shrink: 0; }
.content-wrap { height: 100%; min-width: 0; display: flex; flex-direction: column; }
.header { background: #fff; border-bottom: 1px solid var(--border); display: flex; align-items: center; justify-content: space-between; height: 60px; flex-shrink: 0; padding: 0 24px; }
.main { padding: 0; background: var(--bg); flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; }
</style>
