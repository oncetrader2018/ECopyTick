//+------------------------------------------------------------------+
//|                  ECopyTick_Lib.mqh                                |
//|   MQL5 共享库：JSON 构造 / 解析 / HTTP(WebRequest) 封装           |
//|   配合 ECopyTick 服务端（ECopyAPI）使用                          |
//+------------------------------------------------------------------+
#property strict

#include <Trade/Trade.mqh>

//+------------------------------------------------------------------+
//| 简易 JSON 工具（MQL5 无内置 JSON 解析器）                        |
//+------------------------------------------------------------------+

// 转义字符串中的双引号
string JSONEscape(string s)
{
   // 注意：StringReplace 直接原地修改 s 并返回替换次数(int)，不能用其返回值给 string 赋值
   StringReplace(s, "\\", "\\\\");
   StringReplace(s, "\"", "\\\"");
   return s;
}

// 组装信号 JSON（对应服务端 model.Signal）
string BuildSignalJSON(
   string signal_id, string master_id, string event,
   long   ticket, string symbol, string type_,
   double volume, double price, double sl, double tp,
   long   magic, string comment_, double point)
{
   // 时间戳用 long（毫秒），避免对字符串做算术运算
   long ts = TimeCurrent() * 1000;
   return StringFormat(
      "{\"signal_id\":\"%s\",\"master_id\":\"%s\",\"event\":\"%s\",\"ticket\":%lld,"
      "\"symbol\":\"%s\",\"type\":\"%s\",\"volume\":%f,\"price\":%f,\"sl\":%f,\"tp\":%f,"
      "\"point\":%f,\"timestamp\":%lld,\"magic\":%lld,\"comment\":\"%s\"}",
      JSONEscape(signal_id), JSONEscape(master_id), JSONEscape(event), ticket,
      JSONEscape(symbol), JSONEscape(type_), volume, price, sl, tp, point,
      ts, magic, JSONEscape(comment_));
}

// 取品种最小价位（用于把价格差换算成"点数"），取不到时回退 1e-5
double SymPoint(string s)
{
   double p = SymbolInfoDouble(s, SYMBOL_POINT);
   return p > 0 ? p : 0.00001;
}

// 取某持仓的平仓成交价（按成交量加权平均），用于 CLOSE 信号携带真实平仓价
double GetClosePrice(ulong ticket)
{
   datetime from = TimeCurrent() - 86400 * 3;
   HistorySelect(from, TimeCurrent());
   double sumP = 0, sumV = 0;
   for(int i = HistoryDealsTotal() - 1; i >= 0; i--)
   {
      ulong dt = HistoryDealGetTicket(i);
      if(HistoryDealGetInteger(dt, DEAL_POSITION_ID) != (long)ticket) continue;
      long entry = HistoryDealGetInteger(dt, DEAL_ENTRY);
      if(entry == DEAL_ENTRY_OUT || entry == DEAL_ENTRY_OUT_BY || entry == DEAL_ENTRY_INOUT)
      {
         double p = HistoryDealGetDouble(dt, DEAL_PRICE);
         double v = HistoryDealGetDouble(dt, DEAL_VOLUME);
         sumP += p * v; sumV += v;
      }
   }
   if(sumV > 0) return sumP / sumV;
   return 0;
}

// 从 JSON 中按 key 提取字符串值（带引号）
bool JSONGetString(string json, string key, string &out)
{
   string needle = "\"" + key + "\":";
   int pos = StringFind(json, needle);
   if(pos < 0) return false;
   pos += StringLen(needle);
   int q1 = StringFind(json, "\"", pos);
   if(q1 < 0) return false;
   int q2 = StringFind(json, "\"", q1 + 1);
   if(q2 < 0) return false;
   out = StringSubstr(json, q1 + 1, q2 - q1 - 1);
   return true;
}

// 从 JSON 中按 key 提取数字值（不带引号）
bool JSONGetNumber(string json, string key, double &out)
{
   string needle = "\"" + key + "\":";
   int pos = StringFind(json, needle);
   if(pos < 0) return false;
   pos += StringLen(needle);
   // 跳过空白
   while(StringGetCharacter(json, pos) == ' ' || StringGetCharacter(json, pos) == '\t') pos++;
   int start = pos;
   while(pos < StringLen(json) && StringGetCharacter(json, pos) != ',' && StringGetCharacter(json, pos) != '}' && StringGetCharacter(json, pos) != ' ')
      pos++;
   string num = StringSubstr(json, start, pos - start);
   out = StringToDouble(num);
   return true;
}

// 从 JSON 中按 key 提取长整型
bool JSONGetLong(string json, string key, long &out)
{
   double d;
   if(!JSONGetNumber(json, key, d)) return false;
   out = (long)d;
   return true;
}

//+------------------------------------------------------------------+
//| HTTP POST 封装（依赖 WebRequest，需在 MT5 选项添加 URL 白名单）  |
//+------------------------------------------------------------------+
bool HTTPSendPOST(string url, string token, string body, string &response)
{
   uchar post[];
   int n = StringToCharArray(body, post, 0, -1, CP_UTF8);
   if(n > 0) ArrayResize(post, n - 1); // 去掉末尾 \0

   // 使用 7 参重载：WebRequest(method, url, headers, timeout_ms, data[], result[], result_headers)
   // headers 为单个字符串，多条以 \r\n 分隔（9 参版是 cookie/referer/timeout，无法带自定义头）
   string headerStr = "Content-Type: application/json\r\n";
   if(StringLen(token) > 0)
      headerStr += "Authorization: Bearer " + token + "\r\n";

   uchar  result[];
   string result_headers;
   int ret = WebRequest("POST", url, headerStr, 5000, post, result, result_headers);
   if(ret == -1)
   {
      Print("WebRequest failed, error=", GetLastError(),
            " (请确认已在 MT5 工具->选项->EA交易->允许WebRequest的URL列表中加入服务器地址)");
      return false;
   }
   response = CharArrayToString(result, 0, ArraySize(result), CP_UTF8);
   if(ret < 200 || ret >= 300)
      Print("HTTP 状态码=", ret, " 响应=", response); // 便于定位 401/404/500 等
   return (ret >= 200 && ret < 300);
}

bool HTTPSendGET(string url, string token, string &response)
{
   string headerStr = "Authorization: Bearer " + token + "\r\n";
   uchar  data[];   // GET 无请求体，传空数组
   uchar  result[];
   string result_headers;
   int ret = WebRequest("GET", url, headerStr, 8000, data, result, result_headers);
   if(ret == -1)
   {
      Print("WebRequest(GET) failed, error=", GetLastError());
      return false;
   }
   response = CharArrayToString(result, 0, ArraySize(result), CP_UTF8);
   // 204/空响应视为无新信号
   if(ret == 204 || StringLen(response) == 0)
      return false;
   if(ret != 200)
      Print("HTTP(GET) 状态码=", ret, " 响应=", response);
   return (ret >= 200 && ret < 300);
}

// 生成简易 UUID（基于时间+随机），用于 signal_id
string GenUUID()
{
   return "sig-" + (string)TimeCurrent() + "-" + (string)MathRand();
}
