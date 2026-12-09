import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useAuthStore = defineStore('auth', () => {
  const token = ref(sessionStorage.getItem('ecopytick_token') || '')
  const role = ref(sessionStorage.getItem('ecopytick_role') || '')
  const id = ref(sessionStorage.getItem('ecopytick_id') || '')

  async function login(apiKey, apiSecret) {
    const r = await api.post('/api/v1/auth/token', {
      api_key: apiKey,
      api_secret: apiSecret,
    })
    token.value = r.data.token
    role.value = r.data.role
    id.value = r.data.id
    sessionStorage.setItem('ecopytick_token', token.value)
    sessionStorage.setItem('ecopytick_role', role.value)
    sessionStorage.setItem('ecopytick_id', id.value)
    return r.data
  }

  function logout() {
    token.value = ''
    role.value = ''
    id.value = ''
    sessionStorage.clear()
  }

  return { token, role, id, login, logout }
})
