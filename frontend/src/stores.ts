import { defineStore } from 'pinia'
import { api, clearToken, setToken } from './api'
import type { User } from './types'

export const useAuth = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem('cicd_token') || '',
    user: null as User | null,
  }),
  getters: {
    isAdmin: (s) => s.user?.role === 'admin',
    logged: (s) => !!s.token,
  },
  actions: {
    async login(username: string, password: string) {
      const r = await api.login(username, password)
      this.token = r.token
      this.user = r.user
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
      clearToken()
    },
  },
})
