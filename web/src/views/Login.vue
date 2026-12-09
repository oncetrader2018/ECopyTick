<template>
  <div class="login-wrap">
    <el-card class="login-card">
      <h2 style="margin-top:0;">ECopyTick 控制台</h2>
      <p style="color:#888;">使用 API Key / Secret 登录获取 JWT</p>
      <el-form :model="form" label-width="90px" @submit.prevent="onLogin">
        <el-form-item label="API Key">
          <el-input v-model="form.api_key" placeholder="如 mk_demo / sk_demo / admin" />
        </el-form-item>
        <el-form-item label="API Secret">
          <el-input v-model="form.api_secret" type="password" show-password placeholder="对应 secret" />
        </el-form-item>
        <el-button type="primary" :loading="loading" @click="onLogin" style="width:100%">登录</el-button>
      </el-form>
      <el-alert v-if="err" :title="err" type="error" show-icon style="margin-top:12px;" :closable="false" />
    </el-card>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '../store/auth'

const auth = useAuthStore()
const router = useRouter()
const form = ref({ api_key: '', api_secret: '' })
const loading = ref(false)
const err = ref('')

async function onLogin() {
  err.value = ''
  loading.value = true
  try {
    const data = await auth.login(form.value.api_key, form.value.api_secret)
    ElMessage.success('登录成功：' + data.role)
    router.push('/dashboard')
  } catch (e) {
    err.value = (e.response && e.response.data && e.response.data.error) || '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login-wrap { height: 100vh; display: flex; align-items: center; justify-content: center; background: #f0f2f5; }
.login-card { width: 380px; }
</style>
