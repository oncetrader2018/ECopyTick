package handler

import (
	"strconv"
	"time"
)

func atoiSafe(s string) (int, error) {
	return strconv.Atoi(s)
}

// parseTime 解析时间筛选参数，支持 RFC3339（前端 toISOString）与 Unix 秒/毫秒时间戳。
// 解析失败返回 ok=false，调用方应忽略该条件。
func parseTime(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e12 { // 毫秒时间戳
			return time.UnixMilli(n).UTC(), true
		}
		return time.Unix(n, 0).UTC(), true
	}
	return time.Time{}, false
}
