import { createRouter, createWebHistory } from 'vue-router'
import { useAuth } from './stores'

const routes = [
  { path: '/login', name: 'login', component: () => import('./views/Login.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('./views/Layout.vue'),
    children: [
      { path: '', name: 'projects', component: () => import('./views/Projects.vue') },
      { path: 'projects/:id', name: 'project', component: () => import('./views/ProjectDetail.vue') },
      { path: 'keys', name: 'keys', component: () => import('./views/Keys.vue'), meta: { admin: true } },
      { path: 'registries', name: 'registries', component: () => import('./views/Registries.vue'), meta: { admin: true } },
      { path: 'users', name: 'users', component: () => import('./views/Users.vue'), meta: { admin: true } },
      { path: 'maintenance', name: 'maintenance', component: () => import('./views/Maintenance.vue'), meta: { admin: true } },
      { path: 'servers', name: 'servers', component: () => import('./views/Servers.vue'), meta: { admin: true } },
      { path: 'profile', name: 'profile', component: () => import('./views/Profile.vue') },
    ],
  },
]

export const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const auth = useAuth()
  if (to.meta.public) return true
  if (!auth.token) return { name: 'login' }
  if (!auth.user) {
    const ok = await auth.restore()
    if (!ok) return { name: 'login' }
  }
  if (to.meta.admin && !auth.isAdmin) return { name: 'projects' }
  return true
})
