//+------------------------------------------------------------------+
//|                ECopyTick_Slave.mq5                               |
//|  Slave EA：消费 ECopyAPI 信号并在本账号执行（PRD 5.3）          |
//|                                                                  |
//|  原理：每 1 秒轮询一次 ECopyAPI 的 /signals/poll（长轮询），     |
//|  拿到 Master 发出的信号后，在本账号按复制规则（手数/品种映射/    |
//|  风控）下单，并通过 /executions 回报执行结果（PRD 6.4）。        |
//|                                                                  |
//|  使用方式：                                                      |
//|   1) MT5 选项允许 WebRequest，并将 API_URL 加入白名单。          |
//|   2) 填入 SLAVE_ID、TOKEN、MASTER_IDS（逗号分隔，可多个）。      |
//|   3) 先在模拟账户验证，再上实盘。                                |
//|                                                                  |
//|  状态持久化：                                                     |
//|   - 游标 g_lastID 与 Ticket 映射已落盘到 MQL5/Files/            |
//|     ecopytick_slave_state.csv，EA 重启后继续增量拉取，           |
//|     避免从历史信号重放造成的重复开仓 / 漏执行。                  |
//+------------------------------------------------------------------+
#property strict
#include "ECopyTick_Lib.mqh"

input string API_URL        = "http://127.0.0.1:8088"; // ECopyAPI 地址（与 Web 控制台同端口）
input string SLAVE_ID       = "slave-da768801";             // 本账号在系统中的 Slave ID
input string TOKEN          = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJzbGF2ZS1kYTc2ODgwMSIsInJvbGUiOiJzbGF2ZSIsImV4cCI6MTc5MzA3OTg5NSwiaWF0IjoxNzkxODcwMjk1fQ.OxUTqtmreMWrVE42PNtXw_H9CULOpwxR7g8f-o5imrY";                      // JWT（Bearer），必填
input string MASTER_IDS     = "master-1d05b838";             // 订阅的 Master，逗号分隔，可多个
input string COPY_MODE      = "ratio";                // ratio（按比例）| fixed（固定手数）
input double RATIO          = 1.0;                     // 比例模式下：本仓手数 = Master手数 * RATIO
input double FIXED_LOT      = 0.1;                     // 固定模式下每笔手数
input double MAX_LOT        = 5.0;                     // 单笔最大手数风控上限（0=不限制）
input string SYMBOL_MAPPING = "";                     // 品种映射，格式 SRC=DST;SRC2=DST2,如XAUUSD=GOLD
input long   MAGIC          = 10001;                   // 本 EA 下单使用的魔术码
input int    SLIPPAGE       = 30;                      // 允许滑点（点）

CTrade trade;

// Ticket 映射：Master 持仓编号 -> 本账号持仓/订单编号（用于平仓/改单时定位）
// 数组上限 2000，超出后不再记录（MVP 限制，生产可改为文件/数据库持久化）
struct TicketMap { long master; long slave; };
TicketMap g_maps[2000];
int       g_mapCount = 0;

// 长轮询游标：上一次成功处理的 signal_id，传给服务端实现"增量拉取/断点续传"
string    g_lastID   = "";

// 本地状态持久化：游标 + Ticket 映射落盘，重启后继续增量拉取（避免重放重复开仓）
string    g_stateFile = "ecopytick_slave_state.csv";
datetime  g_lastSave  = 0;
bool      g_dirty     = false;

// 品种映射表：从 SYMBOL_MAPPING 解析得到，最多 50 条
string g_src[50], g_dst[50];
int    g_mapN = 0;

// 去除字符串首尾空格/制表符（自行实现，避免不同 MQL5 版本 StringTrim* 差异）
string TrimStr(string s)
{
   int a = 0, b = StringLen(s) - 1;
   while(a <= b && (StringGetCharacter(s, a) == ' ' || StringGetCharacter(s, a) == '\t')) a++;
   while(b >= a && (StringGetCharacter(s, b) == ' ' || StringGetCharacter(s, b) == '\t')) b--;
   if(a > b) return "";
   return StringSubstr(s, a, b - a + 1);
}

//+------------------------------------------------------------------+
//| 初始化                                                            |
//+------------------------------------------------------------------+
int OnInit()
{
   if(StringLen(TOKEN) == 0) { Print("Slave: TOKEN 未配置"); return INIT_PARAMETERS_INCORRECT; }
   ParseSymbolMapping();                       // 解析品种映射
   trade.SetExpertMagicNumber(MAGIC);          // 设定本 EA 下单的魔术码（CTrade 正确方法名）
   trade.SetDeviationInPoints((uint)SLIPPAGE); // 设定允许滑点（点数）
   LoadState();                                // 本地缓存（服务器不可用时兜底）
   LoadMappingsFromServer();                  // 从 PG 拉取本 Slave 的映射（多 Slave 权威来源）
   EventSetTimer(1);                          // 注册 1 秒定时器，驱动 OnTimer 轮询
   Print("ECopyTick Slave 已启动，订阅: ", MASTER_IDS);
   return INIT_SUCCEEDED;
}

void OnDeinit(const int reason) { SaveState(); EventKillTimer(); }

//+------------------------------------------------------------------+
//| 定时轮询：为每个订阅的 Master 各拉取一次新信号                   |
//+------------------------------------------------------------------+
void OnTimer()
{
   string masters[];
   int n = StringSplit(MASTER_IDS, ',', masters);
   for(int i = 0; i < n; i++)
      PollMaster(TrimStr(masters[i])); // 去首尾空格，避免配置误输入
   // 状态有变化且距上次落盘超过 2 秒时，写盘（避免高频 IO）
   if(g_dirty && (TimeCurrent() - g_lastSave) >= 2) { SaveState(); g_dirty = false; }
}

void PollMaster(string master)
{
   // topic=该 Master 的 ID；since=上次游标；timeout=1 表示服务端最多阻塞 1 秒（长轮询）
   string url = API_URL + "/api/v1/signals/poll?topic=" + master +
                "&since=" + g_lastID + "&timeout=1";
   string resp;
   if(!HTTPSendGET(url, TOKEN, resp))
      return; // 无新信号（204/超时）或网络错误，直接返回，下一秒再试
   // 更新游标：以本次信号的 signal_id 作为下次拉取起点，避免重复处理
   string sid;
   if(JSONGetString(resp, "signal_id", sid) && sid != g_lastID)
   {
      g_lastID = sid;
      g_dirty  = true;
   }
   // 调试日志：在专家日志可直观看到是否收到信号
   string ev = "", sym = ""; long tk = 0;
   JSONGetString(resp, "event", ev); JSONGetString(resp, "symbol", sym); JSONGetLong(resp, "ticket", tk);
   Print("Slave: 收到信号 [", ev, "] ", sym, " #", tk, " sid=", sid);
   ProcessSignal(resp);
}

//+------------------------------------------------------------------+
//| 执行信号：根据 event 类型在本地执行对应交易动作                   |
//+------------------------------------------------------------------+
void ProcessSignal(string json)
{
   string event, symbol, type_, sid, mid;
   long   ticket;
   double volume, price, sl, tp;
   // 从 JSON 中解析各字段（见 ECopyTick_Lib.mqh 的简易 JSON 解析器）
   JSONGetString(json, "event",  event);
   JSONGetString(json, "symbol", symbol);
   JSONGetString(json, "type",   type_);
   JSONGetString(json, "signal_id", sid);
   JSONGetString(json, "master_id", mid);
   JSONGetLong(json,  "ticket", ticket);   // Master 侧持仓/挂单编号
   JSONGetNumber(json, "volume", volume);
   JSONGetNumber(json, "price",  price);
   JSONGetNumber(json, "sl",     sl);
   JSONGetNumber(json, "tp",     tp);

   // 品种映射：Master 的 XAUUSD 可能要复制到本账号的 GOLD
   string sym = MapSymbol(symbol);
   if(StringLen(sym) == 0) sym = symbol;   // 未配置映射则使用原品种

   if(event == "OPEN")
   {
      // 计算本仓手数（含比例/固定/上限/步长归一化）
      double v = ComputeVolume(volume, sym);
      bool ok = false;
      // 第 3 个参数为价格：传 0 表示市价单（按当前价格成交）
      if(type_ == "BUY")        ok = trade.Buy(v, sym, 0, sl>0?sl:0, tp>0?tp:0);
      else if(type_ == "SELL")  ok = trade.Sell(v, sym, 0, sl>0?sl:0, tp>0?tp:0);
      // 下单成功后：记录本地映射，并上报 PG（多 Slave 各存各的 master->slave）
      if(ok)
      {
         long slTicket = (long)trade.ResultOrder();
         AddMapping(ticket, slTicket);
         PostTicketMapping(mid, ticket, slTicket, sym);
      }
      if(!ok)
         Print("Slave: 市价开仓失败 sym=[", sym, "] vol=", v, " retcode=", trade.ResultRetcode(), " ", trade.ResultRetcodeDescription());
      Ack(sid, ok ? "FILLED" : "ERROR", trade.ResultOrder(), trade.ResultRetcode(), trade.ResultPrice(), SymPoint(sym));
   }
   else if(event == "CLOSE")
   {
      // 通过映射找到本账号对应的持仓编号，整体平仓
      long slave = FindSlave(ticket);
      bool ok = (slave != 0) ? trade.PositionClose(slave) : false;
      Ack(sid, ok ? "FILLED" : "ERROR", slave, trade.ResultRetcode(), trade.ResultPrice(), SymPoint(sym));
   }
   else if(event == "PARTIAL_CLOSE")
   {
      // 部分平仓：平掉"信号手数"对应的部分
      long slave = FindSlave(ticket);
      bool ok = false;
      if(slave != 0 && PositionSelectByTicket(slave))
         ok = trade.PositionClosePartial(PositionGetString(POSITION_SYMBOL), ComputeVolume(volume, sym));
      Ack(sid, ok ? "PARTIAL" : "ERROR", slave, trade.ResultRetcode(), trade.ResultPrice(), SymPoint(sym));
   }
   else if(event == "MODIFY")
   {
      // 修改持仓的止损/止盈
      long slave = FindSlave(ticket);
      bool ok = (slave != 0) ? trade.PositionModify(slave, sl>0?sl:0, tp>0?tp:0) : false;
      Ack(sid, ok ? "FILLED" : "ERROR", slave, trade.ResultRetcode(), 0, SymPoint(sym));
   }
   else if(event == "PENDING_CANCEL")
   {
      // 删除本地对应的挂单
      long slave = FindSlave(ticket);
      bool ok = (slave != 0) ? trade.OrderDelete(slave) : false;
      Ack(sid, ok ? "FILLED" : "ERROR", slave, trade.ResultRetcode(), 0, SymPoint(sym));
   }
   else if(event == "PENDING_OPEN")
   {
      // 在本地放置对应的挂单（6 种类型）
      double v = ComputeVolume(volume, sym);
      bool ok = false;
      if(type_ == "BUY_LIMIT")           ok = trade.BuyLimit(v, price, sym, sl>0?sl:0, tp>0?tp:0);
      else if(type_ == "SELL_LIMIT")     ok = trade.SellLimit(v, price, sym, sl>0?sl:0, tp>0?tp:0);
      else if(type_ == "BUY_STOP")       ok = trade.BuyStop(v, price, sym, sl>0?sl:0, tp>0?tp:0);
      else if(type_ == "SELL_STOP")      ok = trade.SellStop(v, price, sym, sl>0?sl:0, tp>0?tp:0);
      else if(type_ == "BUY_STOP_LIMIT")  ok = trade.BuyStop(v, price, sym, sl>0?sl:0, tp>0?tp:0);  // 组合挂单降级为 STOP（MVP）
      else if(type_ == "SELL_STOP_LIMIT") ok = trade.SellStop(v, price, sym, sl>0?sl:0, tp>0?tp:0);
      if(ok)
      {
         long slTicket = (long)trade.ResultOrder();
         AddMapping(ticket, slTicket);
         PostTicketMapping(mid, ticket, slTicket, sym);
      }
      Ack(sid, ok ? "FILLED" : "ERROR", trade.ResultOrder(), trade.ResultRetcode(), trade.ResultPrice(), SymPoint(sym));
   }
   else if(event == "PENDING_MODIFY")
   {
      // 修改本地对应的挂单（触发价 / 止损 / 止盈；交易量不可改）
      long slave = FindSlave(ticket);
      bool ok = (slave != 0) ? trade.OrderModify(slave, price, sl>0?sl:0, tp>0?tp:0, ORDER_TIME_GTC, 0, SLIPPAGE) : false;
      Ack(sid, ok ? "FILLED" : "ERROR", slave, trade.ResultRetcode(), 0, SymPoint(sym));
   }
   else
   {
      Print("Slave: 未知事件 ", event);
   }
}

// 执行回报（PRD 6.4）：每次执行后回调，供管理端/审计查看结果
void Ack(string signal_id, string status, long slave_ticket, int retcode, double price, double point)
{
   // 错误字段：仅执行失败时填返回码与描述，成功时留空（避免把 10009/DONE 误报为错误）
   string err = "";
   if(status == "ERROR")
      err = StringFormat("%d %s", retcode, trade.ResultRetcodeDescription());
   string body = StringFormat(
      "{\"signal_id\":\"%s\",\"slave_id\":\"%s\",\"status\":\"%s\",\"slave_ticket\":%lld,\"price\":%s,\"point\":%s,\"error\":\"%s\"}",
      JSONEscape(signal_id), JSONEscape(SLAVE_ID), status, slave_ticket,
      DoubleToString(price, 5), DoubleToString(point, 8), JSONEscape(err));
   string resp;
   HTTPSendPOST(API_URL + "/api/v1/executions", TOKEN, body, resp);
}

//+------------------------------------------------------------------+
//| 工具函数                                                          |
//+------------------------------------------------------------------+
// 根据复制规则计算本仓手数：
//   1) fixed 模式直接用 FIXED_LOT；ratio 模式用 Master手数 * RATIO
//   2) 超过 MAX_LOT 则截断（风控上限）
//   3) 小于等于 0 时回退到 FIXED_LOT（再不行用 0.01）
//   4) 按"目标品种 sym"的最小交易步长取整并满足最小手数（ brokers 不接受非法手数）
double ComputeVolume(double masterVol, string sym)
{
   double v = (COPY_MODE == "fixed") ? FIXED_LOT : masterVol * RATIO;
   if(MAX_LOT > 0 && v > MAX_LOT) v = MAX_LOT;
   if(v <= 0) v = (FIXED_LOT > 0 ? FIXED_LOT : 0.01);

   // 注意：必须用目标品种 sym 的步长/最小手数归一化，而非 EA 所在图表品种
   double step = SymbolInfoDouble(sym, SYMBOL_VOLUME_STEP);
   double minv = SymbolInfoDouble(sym, SYMBOL_VOLUME_MIN);
   if(step > 0)
   {
      v = MathFloor(v / step) * step;   // 向下取整到合规步长
      if(v < minv) v = minv;            // 不得低于最小手数
   }
   return v;
}

string MapSymbol(string src)
{
   for(int i = 0; i < g_mapN; i++)
      if(g_src[i] == src) return g_dst[i];
   return "";
}

void ParseSymbolMapping()
{
   string parts[];
   int n = StringSplit(SYMBOL_MAPPING, ';', parts);
   g_mapN = 0;
   for(int i = 0; i < n && g_mapN < 50; i++)
   {
      string kv[];
      if(StringSplit(parts[i], '=', kv) == 2)
      {
         g_src[g_mapN] = TrimStr(kv[0]);
         g_dst[g_mapN] = TrimStr(kv[1]);
         g_mapN++;
      }
   }
}

void AddMapping(long master, long slave)
{
   if(g_mapCount >= 2000 || master == 0 || slave == 0) return;
   g_maps[g_mapCount].master = master;
   g_maps[g_mapCount].slave  = slave;
   g_mapCount++;
   g_dirty = true;
}

long FindSlave(long master)
{
   for(int i = 0; i < g_mapCount; i++)
      if(g_maps[i].master == master) return g_maps[i].slave;
   return 0;
}

//+------------------------------------------------------------------+
//| 本地状态持久化：游标 + Ticket 映射落盘为 TXT（按行），重启后续拉   |
//+------------------------------------------------------------------+
void LoadState()
{
   int h = FileOpen(g_stateFile, FILE_READ | FILE_TXT | FILE_ANSI);
   if(h == INVALID_HANDLE) return;
   if(!FileIsEnding(h))
   {
      string s = FileReadString(h);
      if(StringLen(s) > 0) g_lastID = s;
   }
   while(!FileIsEnding(h))
   {
      string line = FileReadString(h);
      if(StringLen(line) == 0) continue;
      string kv[2];
      if(StringSplit(line, ';', kv) == 2 && g_mapCount < 2000)
      {
         g_maps[g_mapCount].master = StringToInteger(kv[0]);
         g_maps[g_mapCount].slave  = StringToInteger(kv[1]);
         g_mapCount++;
      }
   }
   FileClose(h);
   Print("Slave: 已载入本地状态 游标=", g_lastID, " 映射数=", g_mapCount);
}

void SaveState()
{
   int h = FileOpen(g_stateFile, FILE_WRITE | FILE_TXT | FILE_ANSI);
   if(h == INVALID_HANDLE) return;
   FileWrite(h, g_lastID);                        // 第一行：游标 signal_id
   for(int i = 0; i < g_mapCount; i++)
      FileWrite(h, IntegerToString(g_maps[i].master) + ";" + IntegerToString(g_maps[i].slave));
   FileClose(h);
   g_lastSave = TimeCurrent();
}

//+------------------------------------------------------------------+
//| 上报 / 拉取 Ticket 映射到 PG（多 Slave 场景按 slave_id 隔离）       |
//+------------------------------------------------------------------+
void PostTicketMapping(string masterID, long masterTicket, long slaveTicket, string symbol)
{
   string body = StringFormat(
      "{\"master_id\":\"%s\",\"master_ticket\":%lld,\"slave_ticket\":%lld,\"symbol\":\"%s\"}",
      JSONEscape(masterID), masterTicket, slaveTicket, JSONEscape(symbol));
   string resp;
   if(!HTTPSendPOST(API_URL + "/api/v1/ticket-mappings", TOKEN, body, resp))
      Print("Slave: 映射上报失败 master=", masterTicket, " slave=", slaveTicket);
}

void LoadMappingsFromServer()
{
   string resp;
   if(!HTTPSendGET(API_URL + "/api/v1/ticket-mappings", TOKEN, resp)) return;
   int from = 0, guard = 0;
   while(guard++ < 5000)
   {
      int obj = StringFind(resp, "\"master_ticket\"", from);
      if(obj < 0) break;
      int objStart = StringFind(resp, "{", obj);
      int objEnd   = StringFind(resp, "}", obj);
      if(objStart < 0 || objEnd < 0 || objEnd < objStart) break;
      string item = StringSubstr(resp, objStart, objEnd - objStart + 1);
      long mt, st;
      if(JSONGetLong(item, "master_ticket", mt) && JSONGetLong(item, "slave_ticket", st) && mt != 0 && st != 0)
      {
         if(FindSlave(mt) == 0 && g_mapCount < 2000)
         {
            g_maps[g_mapCount].master = mt;
            g_maps[g_mapCount].slave  = st;
            g_mapCount++;
         }
      }
      from = objEnd + 1;
   }
   Print("Slave: 已从服务端载入映射 ", g_mapCount, " 条");
}

//+------------------------------------------------------------------+
//| OnTick 占位：本 EA 逻辑由定时器轮询驱动，无需逐 tick 处理        |
//+------------------------------------------------------------------+
void OnTick() {}
//+------------------------------------------------------------------+
