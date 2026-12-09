<template>
  <div>
    <el-alert v-if="error" type="error" :closable="false" :title="'查询失败：' + error" style="margin-bottom:12px;" />
    <el-row :gutter="16">
      <el-col :span="8"><el-card><div class="stat-label">Master 账号</div><div class="stat-num">{{ stats.masters }}</div></el-card></el-col>
      <el-col :span="8"><el-card><div class="stat-label">Slave 账号</div><div class="stat-num">{{ stats.slaves }}</div></el-card></el-col>
      <el-col :span="8"><el-card><div class="stat-label">近 100 条信号</div><div class="stat-num">{{ stats.signals }}</div></el-card></el-col>
    </el-row>

    <el-card style="margin-top:16px;">
      <template #header>
        <div style="display:flex;gap:12px;align-items:center;flex-wrap:wrap;">
          <span>最近信号</span>
          <el-select v-model="master" placeholder="全部 Master" clearable style="width:180px;" @change="refresh">
            <el-option v-for="m in masters" :key="m.id" :label="m.id" :value="m.id" />
          </el-select>
          <el-input v-model="ticket" placeholder="Ticket" clearable style="width:140px;" @keyup.enter="refresh" />
          <el-select v-model="direction" placeholder="全部方向" clearable style="width:160px;" @change="refresh">
            <el-option v-for="d in directions" :key="d" :label="d" :value="d" />
          </el-select>
          <el-select v-model="status" placeholder="全部状态" clearable style="width:160px;" @change="refresh">
            <el-option v-for="s in statuses" :key="s" :label="s" :value="s" />
          </el-select>
          <el-date-picker v-model="timeRange" type="datetimerange" range-separator="至"
            start-placeholder="开始时间" end-placeholder="结束时间" style="width:380px;" @change="refresh" />
          <el-button type="primary" @click="refresh">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </div>
      </template>
      <el-table :data="recent" size="small" max-height="420" v-loading="loading">
        <el-table-column prop="signal_id" label="Signal ID" width="260" />
        <el-table-column prop="master_id" label="Master" width="140" />
        <el-table-column prop="event" label="事件" width="130" />
        <el-table-column prop="ticket" label="Ticket" width="100" />
        <el-table-column prop="symbol" label="品种" width="100" />
        <el-table-column prop="type" label="方向" width="90" />
        <el-table-column prop="volume" label="手数" width="90" />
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
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import api from '../api'

const stats = ref({ masters: 0, slaves: 0, signals: 0 })
const recent = ref([])
const loading = ref(false)
const error = ref('')
const master = ref('')
const ticket = ref('')
const direction = ref('')
const status = ref('')
const timeRange = ref(null)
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
async function refresh() {
  try {
    const [m, s, sig] = await Promise.all([
      api.get('/api/v1/masters'),
      api.get('/api/v1/slaves'),
      api.get('/api/v1/signals' + buildQuery()),
    ])
    stats.value = {
      masters: (m.data.masters || []).length,
      slaves: (s.data.slaves || []).length,
      signals: (sig.data.signals || []).length,
    }
    recent.value = sig.data.signals || []
    error.value = ''
    loading.value = false
  } catch (e) {
    error.value = (e.response && e.response.data && e.response.data.error) || e.message || '网络错误'
    loading.value = false
    /* 轮询错误已在界面提示，不阻断其它刷新 */
  }
}
function reset() {
  master.value = ''
  ticket.value = ''
  direction.value = ''
  status.value = ''
  timeRange.value = null
  refresh()
}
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

onMounted(() => { loadMasters(); refresh(); timer = setInterval(refresh, 3000) })
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.stat-label { color: #888; font-size: 13px; }
.stat-num { font-size: 28px; font-weight: 600; margin-top: 6px; }
</style>
