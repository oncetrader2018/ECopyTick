//+------------------------------------------------------------------+
//|               ECopyTick_DynRisk.mqh                                |
//|  动态风控函数库：动态移动止损(TS) / 动态减仓(PC) / 动态移动止盈(TTP) |
//|  适用于 Slave EA 管理的跟单持仓（按 MAGIC 识别）。                |
//|                                                                  |
//|  设计要点：                                                      |
//|   - TS  动态移动止损：盈利达到激活点数后，把止损移到"价格 - 跟随  |
//|         距离"并只向有利方向移动（含保本线），锁定利润。          |
//|   - TTP 动态移动止盈：盈利达到激活点数后记录价格极值点；当从极值 |
//|         回撤超过距离时全平，落袋为安。                            |
//|   - PC  动态减仓：盈利达到各档点数时分档平掉部分仓位（如先平50%  |
//|         再平30%），各档位只触发一次。                             |
//|                                                                  |
//|  注意：本文件被 Slave 在已 #include <Trade/Trade.mqh>（经 Lib）   |
//|  之后引入，故 CTrade 类型已可见，此处不再重复 include。          |
//+------------------------------------------------------------------+
#property strict

// 单持仓动态风控状态
struct DynState {
   long   ticket;       // 持仓编号（slave 侧）
   double bestPrice;    // 触发后价格极值（TS/TTP 共用，BUY 记最高、SELL 记最低）
   double lastSL;       // 已设置的最近止损（仅向有利方向移动）
   bool   tsOn;         // TS 是否已激活
   bool   ttpOn;        // TTP 是否已激活
   int    pcDone;       // 已触发的减仓档位掩码（bit0=第1档 ...）
};

// 动态风控配置（由 Slave 输入参数填充后传入）
struct DynConfig {
   bool   tsEnable;   double tsTrigger; double tsDist; double tsStep;
   bool   ttpEnable;  double ttpTrigger; double ttpDist;
   bool   pcEnable;   double pcTrig[3];  double pcFrac[3]; int pcLevels;
};

// 在状态数组中查找指定 ticket
int DynFind(DynState &arr[], int count, long ticket)
{
   for(int i = 0; i < count; i++) if(arr[i].ticket == ticket) return i;
   return -1;
}

// 确保状态存在（不存在则新建并用初始 SL/价格初始化），返回索引
int DynEnsure(DynState &arr[], int &count, long ticket, double initSL, double initPrice)
{
   int idx = DynFind(arr, count, ticket);
   if(idx >= 0) return idx;
   if(count >= 500) return -1;
   arr[count].ticket    = ticket;
   arr[count].lastSL    = initSL;
   arr[count].bestPrice = initPrice;
   arr[count].tsOn      = false;
   arr[count].ttpOn     = false;
   arr[count].pcDone    = 0;
   count++;
   return count - 1;
}

// 删除指定索引的状态
void DynRemove(DynState &arr[], int &count, int idx)
{
   if(idx < 0 || idx >= count) return;
   for(int i = idx; i < count - 1; i++) arr[i] = arr[i + 1];
   count--;
}

// 对单个持仓应用动态风控（直接通过 trade 执行改单/平仓）
// 参数：trade=交易对象, st=该持仓状态, cfg=配置,
//       ticket/symbol/type/volume/openPrice/curPrice/point=持仓与行情数据
void DynManage(CTrade &trade, DynState &st, DynConfig &cfg,
               long ticket, string symbol, ENUM_POSITION_TYPE type,
               double volume, double openPrice, double curPrice, double point)
{
   if(point <= 0) point = 0.00001;
   if(volume <= 0) return;
   PositionSelectByTicket((ulong)ticket);   // 确保后续 PositionGet* 指向本持仓

   bool isBuy = (type == POSITION_TYPE_BUY);

   // 当前盈利点数（价格差 / 最小价位）
   double profitPts = isBuy ? (curPrice - openPrice) / point : (openPrice - curPrice) / point;

   // 更新价格极值（TTP 用）
   if(st.bestPrice <= 0) st.bestPrice = curPrice;
   st.bestPrice = isBuy ? MathMax(st.bestPrice, curPrice) : MathMin(st.bestPrice, curPrice);

   // ---------- 动态移动止盈 TTP：盈利回撤平仓 ----------
   if(cfg.ttpEnable)
   {
      if(profitPts >= cfg.ttpTrigger) st.ttpOn = true;
      if(st.ttpOn)
      {
         double dd = cfg.ttpDist * point;
         bool hit = isBuy ? (st.bestPrice - curPrice >= dd) : (curPrice - st.bestPrice >= dd);
         if(hit)
         {
            if(trade.PositionClose(ticket))
               Print("DynRisk: TTP 回撤平仓 #", ticket, " 盈利点数=", (int)profitPts);
            else
               Print("DynRisk: TTP 平仓失败 #", ticket, " retcode=", trade.ResultRetcode());
            return;   // 已平仓，无需再处理
         }
      }
   }

   // ---------- 动态移动止损 TS ----------
   if(cfg.tsEnable && profitPts >= cfg.tsTrigger)
   {
      st.tsOn = true;
      double step = cfg.tsStep * point;
      double newSL;
      if(isBuy)
      {
         newSL = curPrice - cfg.tsDist * point;
         if(newSL < openPrice) newSL = openPrice;       // 至少保本
         if(newSL <= st.lastSL + step) return;          // 仅向有利方向移动
      }
      else
      {
         newSL = curPrice + cfg.tsDist * point;
         if(newSL > openPrice) newSL = openPrice;       // 至少保本
         if(newSL >= st.lastSL - step) return;          // 仅向有利方向移动
      }
      double tp = PositionGetDouble(POSITION_TP);
      if(trade.PositionModify(ticket, newSL, tp))
         st.lastSL = newSL;
      else
         Print("DynRisk: TS 改单失败 #", ticket, " retcode=", trade.ResultRetcode());
   }

   // ---------- 动态减仓 PC ----------
   if(cfg.pcEnable)
   {
      for(int L = 0; L < cfg.pcLevels && L < 3; L++)
      {
         if(profitPts >= cfg.pcTrig[L] && (st.pcDone & (1 << L)) == 0)
         {
            double closeVol = volume * cfg.pcFrac[L];
            // 按品种步长归一化
            double stepv = SymbolInfoDouble(symbol, SYMBOL_VOLUME_STEP);
            double minv  = SymbolInfoDouble(symbol, SYMBOL_VOLUME_MIN);
            if(stepv > 0) closeVol = MathFloor(closeVol / stepv) * stepv;
            if(closeVol >= minv && closeVol < volume)
            {
               if(trade.PositionClosePartial(symbol, closeVol))
               {
                  st.pcDone |= (1 << L);
                  Print("DynRisk: PC 减仓 #", ticket, " 档位=", L + 1, " 平掉=", closeVol);
               }
               else
                  Print("DynRisk: PC 减仓失败 #", ticket, " retcode=", trade.ResultRetcode());
            }
         }
      }
   }
}
