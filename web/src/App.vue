<template>
  <Login v-if="!auth.token" />
  <el-container v-else style="height: 100vh">
    <el-aside width="220px" style="background: #001529">
      <div style="color:#fff;font-size:18px;font-weight:600;padding:18px 16px;">ECopyTick</div>
      <el-menu
        background-color="#001529"
        text-color="#fff"
        active-text-color="#ffd04b"
        router
        :default-active="activePath"
      >
        <el-menu-item index="/dashboard">概览</el-menu-item>
        <el-menu-item index="/masters">Master 账号</el-menu-item>
        <el-menu-item index="/slaves">Slave 账号</el-menu-item>
        <el-menu-item index="/signals">信号流水</el-menu-item>
        <el-menu-item index="/executions">执行回报</el-menu-item>
        <el-menu-item index="/audit">审计日志</el-menu-item>
        <el-menu-item index="/analytics">账号统计</el-menu-item>
        <el-menu-item index="/ea-guide">EA 使用指南</el-menu-item>
      </el-menu>
    </el-aside>
    <el-container>
      <el-header style="display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #eee;">
        <span>{{ currentTitle }}</span>
        <div>
          <el-tag type="info" style="margin-right:12px;">{{ auth.role }} / {{ auth.id }}</el-tag>
          <el-button size="small" @click="onLogout">退出</el-button>
        </div>
      </el-header>
      <el-main>
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from './store/auth'
import Login from './views/Login.vue'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const activePath = computed(() => route.path)
const currentTitle = computed(() => route.meta.title || 'ECopyTick')

function onLogout() {
  auth.logout()
  router.push('/dashboard')
}
</script>
