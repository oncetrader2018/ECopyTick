//+------------------------------------------------------------------+
//|                ECopyTick_Master.mq5                              |
//|  Master EA：监控本账号交易，发布信号到 ECopyAPI（PRD 5.1）       |
//|                                                                  |
//|  原理：采用"快照比对"。EA 启动时建立一份持仓+挂单的基线快照，     |
//|  此后每发生一次交易事务（或每秒轮询）就重新快照，与旧快照对比：  |
//|    - 新增持仓            -> OPEN                                  |
//|    - 持仓消失            -> CLOSE                                 |
//|    - 持仓手数减少        -> PARTIAL_CLOSE（减仓）                 |
//|    - 持仓 SL/TP 变化     -> MODIFY（移动止损/止盈/追踪/保本/取消）|
//|    - 新增挂单            -> PENDING_OPEN                          |
//|    - 挂单消失            -> PENDING_CANCEL                        |
//|    - 挂单价格/SL/TP变化  -> PENDING_MODIFY                        |
//|  由此"任何订单信息的变更"都会被发布为信号，无需为每种行为单独写码。|
//|                                                                  |
//|  使用方式：                                                      |
//|   1) MT5 工具->选项->EA交易 勾选"允许WebRequest"，并将 API_URL    |
//|      加入白名单（注意：MT5 白名单只接受 IP，如 http://127.0.0.1:8080|
//|      填 localhost 会被拒绝，EA 报 4014）。                        |
//|   2) 填入 MASTER_ID 与 TOKEN（在 Web 控制台对应账号页"生成 Token"）。|
//|   3) 先在模拟账户验证，再上实盘。                                |
//+------------------------------------------------------------------+
#property strict
#include "ECopyTick_Lib.mqh"

input string API_URL      = "http://127.0.0.1:8088";    // ECopyAPI 地址（白名单须用 IP）114.67.222.57:8080  | http://127.0.0.1:8088/
input string MASTER_ID    = "master-1d05b838";              // 本账号在系统中的 Master ID
input string TOKEN        = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJtYXN0ZXItMWQwNWI4MzgiLCJyb2xlIjoibWFzdGVyIiwiZXhwIjoxNzkzMDYyNzg4LCJpYXQiOjE3OTE4NTMxODh9.l7nLq5zHx1N47rQm0TirHmum3DAfRuX4kY-ENmMQAxQ";                             // TOKEN，JWT（Bearer），留空则不发布
input long   MAGIC_FILTER = 0;                              // 0=复制全部；非0=仅复制该 magic 的订单
input string COMMENT_TAG  = "ECopyTick";                    // 信号备注，便于排查

//+------------------------------------------------------------------+
//| 快照结构                                                          |
//+------------------------------------------------------------------+
struct PosRec { ulong ticket; string symbol; int ptype; double volume; double open; double sl; double tp; long magic; };
struct OrdRec { ulong ticket; string symbol; int otype;  double volume; double open; double sl; double tp; long magic; };

PosRec g_pos[200]; int g_posN = 0;
OrdRec g_ord[200]; int g_ordN = 0;
bool   g_ready  = false;   // 基线是否已建立（建立前不发布，避免把已有持仓当新信号）

//+------------------------------------------------------------------+
//| 初始化：建立基线快照                                              |
//+------------------------------------------------------------------+
int OnInit()
{
   g_ready = false;
   Sync();                 // 首次调用仅建立基线，不发布
   EventSetTimer(1);       // 每秒轮询，兜底捕获追踪止损等外部触发的变更
   Print("ECopyTick Master 已启动，MASTER_ID=", MASTER_ID);
   return INIT_SUCCEEDED;
}

void OnDeinit(const int reason) { EventKillTimer(); }

//+------------------------------------------------------------------+
//| 交易事务回调：任何成交/订单变化都触发一次快照比对                  |
//+------------------------------------------------------------------+
void OnTradeTransaction(const MqlTradeTransaction &trans,
                        const MqlTradeRequest &request,
                        const MqlTradeResult &result)
{
   if(StringLen(TOKEN) == 0) return;
   Sync();
}

//+------------------------------------------------------------------+
//| 定时轮询：兜底捕获非事务触发的变更（如追踪止损自动移动 SL）       |
//+------------------------------------------------------------------+
void OnTimer()
{
   if(StringLen(TOKEN) == 0) return;
   Sync();
}

//+------------------------------------------------------------------+
//| OnTick 占位：本 EA 逻辑由交易事务+定时器驱动，无需逐 tick 处理    |
//+------------------------------------------------------------------+
void OnTick() {}

//+------------------------------------------------------------------+
//| 取当前持仓快照（应用 MAGIC_FILTER）                               |
//+------------------------------------------------------------------+
void SnapshotPositions(PosRec &arr[], int &n)
{
   n = 0;
   int total = PositionsTotal();
   for(int i = 0; i < total && n < 200; i++)
   {
      ulong t = PositionGetTicket(i);
      if(t == 0) continue;
      long magic = PositionGetInteger(POSITION_MAGIC);
      if(MAGIC_FILTER != 0 && magic != MAGIC_FILTER) continue;
      arr[n].ticket = t;
      arr[n].symbol = PositionGetString(POSITION_SYMBOL);
      arr[n].ptype  = (int)PositionGetInteger(POSITION_TYPE);
      arr[n].volume = PositionGetDouble(POSITION_VOLUME);
      arr[n].open   = PositionGetDouble(POSITION_PRICE_OPEN);
      arr[n].sl     = PositionGetDouble(POSITION_SL);
      arr[n].tp     = PositionGetDouble(POSITION_TP);
      arr[n].magic  = magic;
      n++;
   }
}

//+------------------------------------------------------------------+
//| 取当前挂单快照（仅限 6 种挂单类型，应用 MAGIC_FILTER）            |
//+------------------------------------------------------------------+
void SnapshotOrders(OrdRec &arr[], int &n)
{
   n = 0;
   int total = OrdersTotal();
   for(int i = 0; i < total && n < 200; i++)
   {
      ulong t = OrderGetTicket(i);
      if(t == 0) continue;
      long magic = OrderGetInteger(ORDER_MAGIC);
      if(MAGIC_FILTER != 0 && magic != MAGIC_FILTER) continue;
      int ot = (int)OrderGetInteger(ORDER_TYPE);
      // 只追踪真正的挂单（市价单的开平由持仓快照体现，不在此列）
      if(ot != ORDER_TYPE_BUY_LIMIT && ot != ORDER_TYPE_SELL_LIMIT &&
         ot != ORDER_TYPE_BUY_STOP  && ot != ORDER_TYPE_SELL_STOP  &&
         ot != ORDER_TYPE_BUY_STOP_LIMIT && ot != ORDER_TYPE_SELL_STOP_LIMIT) continue;
      arr[n].ticket = t;
      arr[n].symbol = OrderGetString(ORDER_SYMBOL);
      arr[n].otype  = ot;
      arr[n].volume = OrderGetDouble(ORDER_VOLUME_CURRENT);
      arr[n].open   = OrderGetDouble(ORDER_PRICE_OPEN);
      arr[n].sl     = OrderGetDouble(ORDER_SL);
      arr[n].tp     = OrderGetDouble(ORDER_TP);
      arr[n].magic  = magic;
      n++;
   }
}

//+------------------------------------------------------------------+
//| 查找辅助                                                          |
//+------------------------------------------------------------------+
int FindPos(PosRec &arr[], int n, ulong ticket)
{
   for(int i = 0; i < n; i++) if(arr[i].ticket == ticket) return i;
   return -1;
}
int FindOrd(OrdRec &arr[], int n, ulong ticket)
{
   for(int i = 0; i < n; i++) if(arr[i].ticket == ticket) return i;
   return -1;
}

//+------------------------------------------------------------------+
//| 快照拷贝                                                          |
//+------------------------------------------------------------------+
void CopyPositions(PosRec &src[], int sn, PosRec &dst[], int &dn)
{
   dn = sn;
   for(int i = 0; i < sn; i++) dst[i] = src[i];
}
void CopyOrders(OrdRec &src[], int sn, OrdRec &dst[], int &dn)
{
   dn = sn;
   for(int i = 0; i < sn; i++) dst[i] = src[i];
}

//+------------------------------------------------------------------+
//| 类型字符串映射                                                    |
//+------------------------------------------------------------------+
string PosTypeStr(int pt)  { return (pt == POSITION_TYPE_BUY) ? "BUY" : "SELL"; }
string OrderTypeStr(int ot)
{
   if(ot == ORDER_TYPE_BUY_LIMIT)          return "BUY_LIMIT";
   if(ot == ORDER_TYPE_SELL_LIMIT)         return "SELL_LIMIT";
   if(ot == ORDER_TYPE_BUY_STOP)           return "BUY_STOP";
   if(ot == ORDER_TYPE_SELL_STOP)          return "SELL_STOP";
   if(ot == ORDER_TYPE_BUY_STOP_LIMIT)     return "BUY_STOP_LIMIT";
   if(ot == ORDER_TYPE_SELL_STOP_LIMIT)    return "SELL_STOP_LIMIT";
   return "BUY_LIMIT";
}

//+------------------------------------------------------------------+
//| 统一发布                                                          |
//+------------------------------------------------------------------+
void PublishSignal(string event, ulong ticket, string symbol, string type_,
                  double volume, double price, double sl, double tp, long magic, double point)
{
   string json = BuildSignalJSON(GenUUID(), MASTER_ID, event, (long)ticket,
                                 symbol, type_, volume, price, sl, tp, magic, COMMENT_TAG, point);
   string resp;
   if(!HTTPSendPOST(API_URL + "/api/v1/signals", TOKEN, json, resp))
      Print("Master: publish failed -> ", json);
   else
      Print("Master: published ", event, " ticket=", ticket, " symbol=", symbol);
}

//+------------------------------------------------------------------+
//| 核心：快照比对并发布变更                                          |
//+------------------------------------------------------------------+
void Sync()
{
   PosRec np[200]; int nN = 0; SnapshotPositions(np, nN);
   OrdRec no[200]; int oN = 0; SnapshotOrders(no, oN);

   // 首次调用：仅建立基线，不发布
   if(!g_ready)
   {
      CopyPositions(np, nN, g_pos, g_posN);
      CopyOrders(no, oN, g_ord, g_ordN);
      g_ready = true;
      Print("Master: 基线快照已建立（", nN, " 持仓, ", oN, " 挂单），开始监听变更");
      return;
   }

   // ---------- 持仓 diff ----------
   // 旧中有、新中无 -> 平仓（全平/反手/锁仓中的平仓部分）
   for(int i = 0; i < g_posN; i++)
   {
      if(FindPos(np, nN, g_pos[i].ticket) < 0)
         PublishSignal("CLOSE", g_pos[i].ticket, g_pos[i].symbol, PosTypeStr(g_pos[i].ptype),
                       g_pos[i].volume, GetClosePrice(g_pos[i].ticket), 0, 0, g_pos[i].magic, SymPoint(g_pos[i].symbol));
   }
   // 新中有
   for(int j = 0; j < nN; j++)
   {
      int k = FindPos(g_pos, g_posN, np[j].ticket);
      if(k < 0)
      {
         // 新增持仓 -> 开仓
         PublishSignal("OPEN", np[j].ticket, np[j].symbol, PosTypeStr(np[j].ptype),
                       np[j].volume, np[j].open, np[j].sl, np[j].tp, np[j].magic, SymPoint(np[j].symbol));
      }
      else
      {
         // 同一持仓：减仓 / SL·TP 变化
         if(np[j].volume < g_pos[k].volume - 1e-9)
         {
            double closed = g_pos[k].volume - np[j].volume;
            PublishSignal("PARTIAL_CLOSE", np[j].ticket, np[j].symbol, PosTypeStr(np[j].ptype),
                          closed, np[j].open, np[j].sl, np[j].tp, np[j].magic, SymPoint(np[j].symbol));
         }
         if(MathAbs(np[j].sl - g_pos[k].sl) > 1e-9 || MathAbs(np[j].tp - g_pos[k].tp) > 1e-9)
         {
            PublishSignal("MODIFY", np[j].ticket, np[j].symbol, PosTypeStr(np[j].ptype),
                          0, 0, np[j].sl, np[j].tp, np[j].magic, SymPoint(np[j].symbol));
         }
      }
   }

   // ---------- 挂单 diff ----------
   // 旧中有、新中无 -> 挂单删除
   for(int i = 0; i < g_ordN; i++)
   {
      if(FindOrd(no, oN, g_ord[i].ticket) < 0)
         PublishSignal("PENDING_CANCEL", g_ord[i].ticket, g_ord[i].symbol, OrderTypeStr(g_ord[i].otype),
                       g_ord[i].volume, g_ord[i].open, g_ord[i].sl, g_ord[i].tp, g_ord[i].magic, SymPoint(g_ord[i].symbol));
   }
   // 新中有
   for(int j = 0; j < oN; j++)
   {
      int k = FindOrd(g_ord, g_ordN, no[j].ticket);
      if(k < 0)
      {
         PublishSignal("PENDING_OPEN", no[j].ticket, no[j].symbol, OrderTypeStr(no[j].otype),
                       no[j].volume, no[j].open, no[j].sl, no[j].tp, no[j].magic, SymPoint(no[j].symbol));
      }
      else
      {
         // 挂单价格 / SL / TP 变化（交易量不可改，忽略）
         if(MathAbs(no[j].open - g_ord[k].open) > 1e-9 ||
            MathAbs(no[j].sl   - g_ord[k].sl)   > 1e-9 ||
            MathAbs(no[j].tp   - g_ord[k].tp)   > 1e-9)
            PublishSignal("PENDING_MODIFY", no[j].ticket, no[j].symbol, OrderTypeStr(no[j].otype),
                          no[j].volume, no[j].open, no[j].sl, no[j].tp, no[j].magic, SymPoint(no[j].symbol));
      }
   }

   // 用新快照覆盖旧快照
   CopyPositions(np, nN, g_pos, g_posN);
   CopyOrders(no, oN, g_ord, g_ordN);
}
//+------------------------------------------------------------------+
