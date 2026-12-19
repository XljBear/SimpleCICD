import { defineStore } from 'pinia'
import { api, clearToken, setToken } from './api'
import type { User } from './types'

export const useAuth = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem('cicd_token') || '',
    user: null as User | null,
    // 两步验证中间令牌：仅在密码正确但需二次校验时短暂持有，不写入 localStorage
    pending2FA: '' as string,
  }),
  getters: {
    isAdmin: (s) => s.user?.role === 'admin',
    logged: (s) => !!s.token,
  },
  actions: {
    async login(username: string, password: string): Promise<boolean> {
      const r = await api.login(username, password)
      if (r.two_factor_required) {
        this.pending2FA = r.token
        return true // 需要二次验证
      }
      this.token = r.token
      this.user = r.user
      setToken(r.token)
      return false
    },
    async login2FA(code: string) {
      if (!this.pending2FA) throw new Error('验证已失效，请重新登录')
      const r = await api.login2FA(this.pending2FA, code)
      this.token = r.token
      this.user = r.user
      this.pending2FA = ''
      setToken(r.token)
    },
    async restore() {
      if (!this.token) return false
      try {
        this.user = await api.me()
        return true
      } catch {
        this.logout()
        return false
      }
    },
    logout() {
      this.token = ''
      this.user = null
      this.pending2FA = ''
      clearToken()
    },
  },
})
