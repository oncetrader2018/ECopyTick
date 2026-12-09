<template>
  <div>
    <h2>EA 使用指南</h2>
    <p class="sub">下载 MQL5 专家顾问（Master / Slave），部署到 MT5 即可让账号之间实时复制交易。</p>

    <!-- 下载区 -->
    <el-row :gutter="16">
      <el-col :span="12">
        <el-card shadow="hover">
          <template #header><b>Master EA（信号源）</b></template>
          <p>加载到<b>被复制</b>的账号，自动把开仓、平仓、部分平仓（减仓）、移动止损/止盈、挂单增删改等动作作为信号发布到 ECopyAPI。</p>
          <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px;">
            <a :href="files.masterEx5" download>
              <el-button type="primary" size="small">下载 .ex5</el-button>
            </a>
            <a :href="files.masterMq5" download>
              <el-button size="small">源码 .mq5</el-button>
            </a>
          </div>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card shadow="hover">
          <template #header><b>Slave EA（跟随者）</b></template>
          <p>加载到<b>目标</b>账号，订阅 Master 信号并按风控规则自动下单。</p>
          <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px;">
            <a :href="files.slaveEx5" download>
              <el-button type="primary" size="small">下载 .ex5</el-button>
            </a>
            <a :href="files.slaveMq5" download>
              <el-button size="small">源码 .mq5</el-button>
            </a>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top:16px;">
      <template #header><b>共享库（编译 EA 时需要）</b></template>
      <p>
        <code>ECopyTick_Lib.mqh</code> 被两个 EA 共同引用，编译/部署时请把它与 <code>.mq5</code> 放在同一目录（或 MT5 的 <code>MQL5/Include</code>）。
      </p>
      <a :href="files.libMqh" download>
        <el-button size="small">下载 ECopyTick_Lib.mqh</el-button>
      </a>
    </el-card>

    <el-alert
      type="info"
      :closable="false"
      style="margin:16px 0;"
      title="一个账号只需挂载一个 EA"
      description="发布端账号挂载 Master EA、执行端账号挂载 Slave EA，不要在同一账号同时挂两个。任一 EA 都会以“快照比对”自动接管该账号的全部订单——持仓开/平、减仓、SL·TP 修改、挂单增删改等，覆盖所有品种，无需按品种或按订单逐个挂载。"
    />

    <el-alert
      type="warning"
      :closable="false"
      style="margin:16px 0;"
      title="MT5 必须开启 WebRequest 并加入白名单（地址须用 IP）"
      description="工具 → 选项 → EA交易：勾选“允许 WebRequest 进行 URL 请求”，并把 API 地址加入允许列表。注意：MT5 白名单<b>只接受 IP 形式</b>（如 http://127.0.0.1:8080），填 localhost 会被拒绝，导致 EA 报 4014（-1）无法连接。"
    />

    <!-- 安装步骤 -->
    <el-card shadow="never" style="margin-bottom:16px;">
      <template #header><b>部署步骤</b></template>
      <el-steps direction="vertical" :active="5" finish-status="success">
        <el-step title="启动服务" description="运行 ECopyAPI（PostgreSQL 后端），浏览器打开 Web 控制台 http://127.0.0.1:8080（或服务器 IP）。" />
        <el-step title="创建账号" description="在“Master 账号 / Slave 账号”页创建对应账号，并点击“生成 Token”取得 JWT。" />
        <el-step title="放入 EA 文件" description="把 ECopyTick_Master.ex5 / ECopyTick_Slave.ex5 及 ECopyTick_Lib.mqh 复制到 MT5 的 MQL5/Experts/ 目录，刷新“导航器”。" />
        <el-step title="配置参数并加载" description="双击 EA，在“属性 → EA 输入参数”填入下方参数（MASTER_ID / SLAVE_ID / TOKEN / API_URL 等），拖到图表加载。" />
        <el-step title="验证" description="在 Master 账号手动下一单，观察 Slave 账号是否跟随，并在 Web 控制台“信号流水 / 执行回报”查看记录。" />
      </el-steps>
    </el-card>

    <!-- 获取 Token -->
    <el-card shadow="never" style="margin-bottom:16px;">
      <template #header><b>获取 TOKEN</b></template>
      <p>EA 的 <code>TOKEN</code> 是 JWT（默认有效期 <b>14 天</b>），填入 EA 的 <code>TOKEN</code> 参数。</p>
      <p><b>推荐做法：</b>在 Web 控制台对应账号页点击“生成 Token”按钮，直接复制 JWT 填入即可（适用于所有账号）。</p>
      <p>注意：Web 控制台创建的账号其 <code>api_secret</code> 不下发前端，<b>无法</b>用 api_key/api_secret 自行换取 Token，必须用“生成 Token”按钮；配置文件/种子账号的 secret 在服务端，可走 <code>POST /api/v1/auth/token</code> 换取。</p>
    </el-card>

    <!-- 参数说明 -->
    <el-row :gutter="16">
      <el-col :span="12">
        <el-card shadow="never">
          <template #header><b>Master EA 参数</b></template>
          <el-table :data="masterParams" size="small" border>
            <el-table-column prop="name" label="参数" width="140" />
            <el-table-column prop="desc" label="说明" />
          </el-table>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card shadow="never">
          <template #header><b>Slave EA 参数</b></template>
          <el-table :data="slaveParams" size="small" border>
            <el-table-column prop="name" label="参数" width="150" />
            <el-table-column prop="desc" label="说明" />
          </el-table>
        </el-card>
      </el-col>
    </el-row>

    <!-- 注意事项 -->
    <el-card shadow="never" style="margin-top:16px;">
      <template #header><b>注意事项 / 已知限制</b></template>
      <ul class="notes">
        <li><b>先模拟后实盘：</b>务必在 MT5 模拟账户跑通全链路，再上真实资金账户。</li>
        <li><b>白名单必填且须用 IP：</b>API 地址的协议与端口都要一致；MT5 白名单<b>不支持 localhost 主机名</b>，必须填 IP（如 <code>http://127.0.0.1:8080</code> 或 <code>http://192.168.1.90:8080</code>），否则 EA 报 4014（-1）。</li>
        <li><b>多 Master：</b>Slave 的 <code>MASTER_IDS</code> 支持逗号分隔多个 Master ID。</li>
        <li><b>品种映射：</b><code>SYMBOL_MAPPING</code> 格式为 <code>SRC=DST;SRC2=DST2</code>（如 <code>XAUUSD=GOLD</code>），未命中时回退到同名品种。</li>
        <li><b>内存态限制（MVP）：</b>Slave 的 Ticket 映射与拉取游标为内存态，<b>EA 重启后会失效</b>，可能与本地已有持仓产生重复开仓；生产环境建议做持久化（文件/数据库）。</li>
        <li><b>netting / hedging：</b>Master 以“成交(Deal)”为最小单元判断开平，对两种账户模型均适用。</li>
      </ul>
    </el-card>
  </div>
</template>

<script setup>
import { ref } from 'vue'

const files = {
  masterEx5: '/ea/ECopyTick_Master.ex5',
  slaveEx5: '/ea/ECopyTick_Slave.ex5',
  masterMq5: '/ea/ECopyTick_Master.mq5',
  slaveMq5: '/ea/ECopyTick_Slave.mq5',
  libMqh: '/ea/ECopyTick_Lib.mqh',
}

const masterParams = ref([
  { name: 'API_URL', desc: 'ECopyAPI 地址，默认 http://127.0.0.1:8080（MT5 白名单只接受 IP，不可用 localhost）' },
  { name: 'MASTER_ID', desc: '本账号在系统中的 Master ID（需先在“Master 账号”页创建）' },
  { name: 'TOKEN', desc: 'JWT（Bearer），用 api_key/api_secret 换取的 Token' },
  { name: 'MAGIC_FILTER', desc: '0=复制全部订单；非0=仅复制该 magic 的订单' },
  { name: 'COMMENT_TAG', desc: '信号备注，便于排查（默认 ECopyTick）' },
])

const slaveParams = ref([
  { name: 'API_URL', desc: 'ECopyAPI 地址，默认 http://127.0.0.1:8080（MT5 白名单只接受 IP）' },
  { name: 'SLAVE_ID', desc: '本账号在系统中的 Slave ID（需先在“Slave 账号”页创建）' },
  { name: 'TOKEN', desc: 'JWT（Bearer），必填' },
  { name: 'MASTER_IDS', desc: '订阅的 Master，逗号分隔，可多个' },
  { name: 'COPY_MODE', desc: 'ratio（按比例）| fixed（固定手数）' },
  { name: 'RATIO', desc: '比例模式：本仓手数 = Master 手数 × RATIO' },
  { name: 'FIXED_LOT', desc: '固定模式：每笔固定手数' },
  { name: 'MAX_LOT', desc: '单笔最大手数风控上限（0=不限制）' },
  { name: 'SYMBOL_MAPPING', desc: '品种映射，格式 SRC=DST;SRC2=DST2' },
  { name: 'MAGIC', desc: '本 EA 下单使用的魔术码（默认 10001）' },
  { name: 'SLIPPAGE', desc: '允许滑点（点，默认 30）' },
])
</script>

<style scoped>
.sub { color: #888; margin-top: -6px; margin-bottom: 16px; }
.notes { line-height: 1.9; padding-left: 18px; }
.notes code { background: #f5f5f5; padding: 1px 4px; border-radius: 3px; }
</style>
