<template>
  <el-card>
    <el-alert v-if="error" type="error" :closable="false" :title="'查询失败：' + error" style="margin-bottom:12px;" />
    <div style="display:flex;gap:12px;align-items:center;margin-bottom:12px;">
      <span>审计日志</span>
      <el-switch v-model="auto" active-text="自动刷新(5s)" />
    </div>
    <el-table :data="list" size="small" max-height="560" v-loading="loading">
      <el-table-column prop="id" label="ID" width="280" />
      <el-table-column prop="actor" label="操作者" width="140" />
      <el-table-column prop="action" label="动作" width="140" />
      <el-table-column prop="detail" label="详情" show-overflow-tooltip />
      <el-table-column label="时间" width="180">
        <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
      </el-table-column>
    </el-table>
  </el-card>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import api from '../api'

const list = ref([])
const loading = ref(false)
const error = ref('')
const auto = ref(true)
let timer = null

async function load() {
  loading.value = true
  try { const r = await api.get('/api/v1/audits?limit=200'); list.value = r.data.audits || []; error.value = '' }
  catch (e) { error.value = (e.response && e.response.data && e.response.data.error) || e.message || '网络错误' }
  finally { loading.value = false }
}
// 时间字段格式化为 YYYY-MM-DD HH:MM:SS（按浏览器本地时区）
function fmtTime(v) {
  if(!v) return '—'
  const d = new Date(v)
  if(isNaN(d.getTime())) return v
  const p = n => (n < 10 ? '0' + n : '' + n)
  return d.getFullYear() + '-' + p(d.getMonth()+1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds())
}
function start() { stop(); if (auto.value) timer = setInterval(load, 5000) }
function stop() { if (timer) clearInterval(timer) }

onMounted(() => { load(); start() })
onUnmounted(stop)
</script>
