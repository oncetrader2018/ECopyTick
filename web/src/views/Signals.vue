<template>
  <el-card>
  <el-alert v-if="error" type="error" :closable="false" :title="'查询失败：' + error" style="margin-bottom:12px;" />
  <div style="display:flex;gap:12px;align-items:center;margin-bottom:12px;flex-wrap:wrap;">
      <span>信号流水</span>
      <el-select v-model="master" placeholder="全部 Master" clearable style="width:180px;">
        <el-option v-for="m in masters" :key="m.id" :label="m.id" :value="m.id" />
      </el-select>
      <el-input v-model="ticket" placeholder="Ticket" clearable style="width:140px;" />
      <el-select v-model="direction" placeholder="全部方向" clearable style="width:160px;">
        <el-option v-for="d in directions" :key="d" :label="d" :value="d" />
      </el-select>
      <el-select v-model="status" placeholder="全部状态" clearable style="width:160px;">
        <el-option v-for="s in statuses" :key="s" :label="s" :value="s" />
      </el-select>
      <el-date-picker v-model="timeRange" type="datetimerange" range-separator="至"
        start-placeholder="开始时间" end-placeholder="结束时间" style="width:380px;" />
      <el-button type="primary" @click="load">查询</el-button>
      <el-button @click="reset">重置</el-button>
      <el-switch v-model="auto" active-text="自动刷新(3s)" />
      <el-tag type="success">共 {{ list.length }} 条</el-tag>
    </div>
    <el-table :data="list" size="small" max-height="560" v-loading="loading">
      <el-table-column prop="signal_id" label="Signal ID" width="280" />
      <el-table-column prop="master_id" label="Master" width="140" />
      <el-table-column prop="event" label="事件" width="130" />
      <el-table-column prop="ticket" label="Ticket" width="100" />
      <el-table-column prop="symbol" label="品种" width="90" />
      <el-table-column prop="type" label="方向" width="90" />
      <el-table-column prop="volume" label="手数" width="80" />
      <el-table-column prop="price" label="价格" width="100">
        <template #default="{ row }">{{ fmt(row.price) }}</template>
      </el-table-column>
      <el-table-column prop="sl" label="SL" width="100">
        <template #default="{ row }">{{ fmt(row.sl) }}</template>
      </el-table-column>
      <el-table-column prop="tp" label="TP" width="100">
        <template #default="{ row }">{{ fmt(row.tp) }}</template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="100" />
      <el-table-column prop="created_at" label="时间" width="160">
        <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
      </el-table-column>
    </el-table>
  </el-card>
</template>

<script setup>
import { ref, watch, onMounted, onUnmounted } from 'vue'
import api from '../api'

const list = ref([])
const loading = ref(false)
const error = ref('')
const master = ref('')
const ticket = ref('')
const direction = ref('')
const status = ref('')
const timeRange = ref(null)
const auto = ref(true)
const masters = ref([])
const directions = ['BUY', 'SELL', 'BUY_LIMIT', 'SELL_LIMIT', 'BUY_STOP', 'SELL_STOP', 'BUY_STOP_LIMIT', 'SELL_STOP_LIMIT']
const statuses = ['PENDING', 'SENT', 'ACKED', 'FAILED', 'EXPIRED']
let timer = null

async function loadMasters() {
  try { const r = await api.get('/api/v1/masters'); masters.value = r.data.masters || [] } catch (e) {}
}
function buildQuery() {
  const p = new URLSearchParams()
  if (master.value) p.set('master', master.value)
  if (ticket.value) p.set('ticket', ticket.value)
  if (direction.value) p.set('type', direction.value)
  if (status.value) p.set('status', status.value)
  if (timeRange.value && timeRange.value[0]) p.set('start', new Date(timeRange.value[0]).toISOString())
  if (timeRange.value && timeRange.value[1]) p.set('end', new Date(timeRange.value[1]).toISOString())
  p.set('limit', '200')
  const s = p.toString()
  return s ? '?' + s : ''
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    const r = await api.get('/api/v1/signals' + buildQuery())
    list.value = r.data.signals || []
  } catch (e) {
    error.value = (e.response && e.response.data && e.response.data.error) || e.message || '网络错误'
  } finally { loading.value = false }
}
function reset() {
  master.value = ''
  ticket.value = ''
  direction.value = ''
  status.value = ''
  timeRange.value = null
  load()
}
function start() { stop(); if (auto.value) timer = setInterval(load, 3000) }
function stop() { if (timer) clearInterval(timer) }
// 价格/止损/止盈为 0 时表示未设置，统一显示破折号
function fmt(v) { return (v && Number(v) > 0) ? Number(v) : '—' }
// 时间字段格式化为 YYYY-MM-DD HH:MM:SS（按浏览器本地时区）
function fmtTime(v) {
  if(!v) return '—'
  const d = new Date(v)
  if(isNaN(d.getTime())) return v
  const p = n => (n < 10 ? '0' + n : '' + n)
  return d.getFullYear() + '-' + p(d.getMonth()+1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds())
}

watch(auto, start)
onMounted(() => { loadMasters(); load(); start() })
onUnmounted(stop)
</script>
