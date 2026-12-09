<template>
  <el-card>
    <div style="display:flex;justify-content:space-between;margin-bottom:12px;">
      <span>Master 账号（发布端）</span>
      <el-button type="primary" size="small" @click="openCreate">新建 Master</el-button>
    </div>
    <el-table :data="list" size="small" v-loading="loading">
      <el-table-column prop="id" label="ID" width="160" />
      <el-table-column prop="name" label="名称" width="160" />
      <el-table-column prop="api_key" label="API Key" width="220" />
      <el-table-column label="创建时间" width="180">
        <template #default="{ row }">{{ fmtTime(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="210">
        <template #default="{ row }">
          <el-button type="primary" size="small" @click="onToken(row.id)">生成 Token</el-button>
          <el-button type="danger" size="small" @click="onDelete(row.id)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="tokenVisible" title="EA 使用的 TOKEN（JWT）" width="560px">
      <p style="margin-top:0;">复制下面的 Token 填入 EA 的 <b>TOKEN</b> 参数（有效期默认 14 天，过期后回到本页重新生成）：</p>
      <el-input v-model="tokenValue" type="textarea" :rows="4" readonly />
      <template #footer>
        <el-button @click="copyToken">复制</el-button>
        <el-button type="primary" @click="tokenVisible=false">关闭</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="visible" title="新建 Master" width="420px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="ID"><el-input v-model="form.id" placeholder="留空自动生成" /></el-form-item>
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="visible=false">取消</el-button>
        <el-button type="primary" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </el-card>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import api from '../api'
import { ElMessage, ElMessageBox } from 'element-plus'

const list = ref([])
const loading = ref(false)
const visible = ref(false)
const tokenVisible = ref(false)
const tokenValue = ref('')
const form = ref({ id: '', name: '' })

// 时间字段格式化为 YYYY-MM-DD HH:MM:SS（按浏览器本地时区）
function fmtTime(v) {
  if(!v) return '—'
  const d = new Date(v)
  if(isNaN(d.getTime())) return v
  const p = n => (n < 10 ? '0' + n : '' + n)
  return d.getFullYear() + '-' + p(d.getMonth()+1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds())
}

async function onToken(id) {
  const r = await api.post('/api/v1/masters/' + id + '/token')
  tokenValue.value = r.data.token
  tokenVisible.value = true
}
async function copyToken() {
  try { await navigator.clipboard.writeText(tokenValue.value); ElMessage.success('已复制') }
  catch { ElMessage.warning('复制失败，请手动选择复制') }
}

async function load() {
  loading.value = true
  try { const r = await api.get('/api/v1/masters'); list.value = r.data.masters || [] }
  finally { loading.value = false }
}
function openCreate() { form.value = { id: '', name: '' }; visible.value = true }
async function onCreate() {
  const r = await api.post('/api/v1/masters', form.value)
  ElMessage.success('已创建，API Key: ' + r.data.api_key)
  visible.value = false
  load()
}
async function onDelete(id) {
  await ElMessageBox.confirm('确认删除该 Master？', '提示', { type: 'warning' })
  await api.delete('/api/v1/masters/' + id)
  ElMessage.success('已删除')
  load()
}
onMounted(load)
</script>
