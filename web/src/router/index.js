import { createRouter, createWebHistory } from 'vue-router'
import Dashboard from '../views/Dashboard.vue'
import Masters from '../views/Masters.vue'
import Slaves from '../views/Slaves.vue'
import Signals from '../views/Signals.vue'
import Executions from '../views/Executions.vue'
import Audit from '../views/Audit.vue'
import Stats from '../views/Stats.vue'
import EAGuide from '../views/EAGuide.vue'

const routes = [
  { path: '/', redirect: '/dashboard' },
  { path: '/dashboard', name: 'dashboard', component: Dashboard, meta: { title: '概览' } },
  { path: '/masters', name: 'masters', component: Masters, meta: { title: 'Master 账号' } },
  { path: '/slaves', name: 'slaves', component: Slaves, meta: { title: 'Slave 账号' } },
  { path: '/signals', name: 'signals', component: Signals, meta: { title: '信号流水' } },
  { path: '/executions', name: 'executions', component: Executions, meta: { title: '执行回报' } },
  { path: '/audit', name: 'audit', component: Audit, meta: { title: '审计日志' } },
  { path: '/analytics', name: 'analytics', component: Stats, meta: { title: '账号统计分析' } },
  { path: '/ea-guide', name: 'ea-guide', component: EAGuide, meta: { title: 'EA 使用指南' } },
]

export default createRouter({
  history: createWebHistory(),
  routes,
})
