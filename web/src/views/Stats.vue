<template>
  <div>
    <h2>账号统计分析</h2>
    <p class="sub">按 Master / Slave 账号汇总：单量、盈利点数、止损点数、纯盈利点数（点数 = 价格差 ÷ 品种最小价位）。</p>

    <el-card shadow="never" style="margin-bottom:16px;">
      <el-form :inline="true">
        <el-form-item label="账号角色">
          <el-select v-model="role" :disabled="!isAdmin" style="width:160px;">
            <el-option label="Master（发布端）" value="master" />
            <el-option label="Slave（执行端）" value="slave" />
          </el-select>
        </el-form-item>
        <el-form-item label="账号 ID">
          <el-input v-model="accountId" :disabled="!isAdmin" placeholder="如 master-1d05b838" clearable style="width:240px;" @keyup.enter="query" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" @click="query">查询</el-button>
        </el-form-item>
      </el-form>
      <el-alert v-if="!isAdmin" type="info" :closable="false" style="margin-top:4px;"
        :title="'当前以 ' + auth.role + ' 身份登录，仅展示本账号（' + auth.id + '）统计'" />
    </el-card>

    <el-row :gutter="16" v-if="stats">
      <el-col :span="6"><el-card><div class="stat-label">单量</div><div class="stat-num">{{ stats.trades }}</div></el-card></el-col>
      <el-col :span="6"><el-card><div class="stat-label">盈利点数</div><div class="stat-num pos">{{ fmt(stats.profit_points) }}</div></el-card></el-col>
      <el-col :span="6"><el-card><div class="stat-label">止损点数</div><div class="stat-num neg">{{ fmt(stats.loss_points) }}</div></el-card></el-col>
      <el-col :span="6"><el-card><div class="stat-label">纯盈利点数</div><div class="stat-num" :class="stats.net_points >= 0 ? 'pos' : 'neg'">{{ fmt(stats.net_points) }}</div></el-card></el-col>
    </el-row>

    <el-alert v-if="error" type="error" :closable="false" :title="error" style="margin-top:16px;" />
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import api from '../api'
import { useAuthStore } from '../store/auth'

const auth = useAuthStore()
const isAdmin = auth.role === 'admin'
const role = ref(isAdmin ? 'master' : auth.role)
const accountId = ref(isAdmin ? '' : auth.id)
const loading = ref(false)
const error = ref('')
const stats = ref(null)

function fmt(v) {
  if (v === null || v === undefined) return '—'
  return Number(v).toFixed(1)
}

async function query() {
  error.value = ''
  stats.value = null
  const qRole = isAdmin ? role.value : auth.role
  const qId = isAdmin ? accountId.value : auth.id
  if (!qId) { error.value = '请填写账号 ID'; return }
  loading.value = true
  try {
    const r = await api.get('/api/v1/analytics?role=' + qRole + '&id=' + encodeURIComponent(qId))
    stats.value = r.data
  } catch (e) {
    error.value = '查询失败：' + (e.response?.data?.error || e.message)
  } finally {
    loading.value = false
  }
}

// 非 Admin 打开即展示本账号统计；Admin 需手动填写账号 ID 后查询
onMounted(() => { if (!isAdmin) query() })
</script>

<style scoped>
.sub { color: #888; margin-top: -6px; margin-bottom: 16px; }
.stat-label { color: #888; font-size: 13px; }
.stat-num { font-size: 28px; font-weight: 600; margin-top: 6px; }
.pos { color: #67c23a; }
.neg { color: #f56c6c; }
</style>
