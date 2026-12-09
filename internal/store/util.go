package store

import (
	"sort"
	"strconv"

	"ecopytick/internal/model"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func sortSignals(s []model.Signal) {
	sort.SliceStable(s, func(i, j int) bool {
		return s[i].Seq < s[j].Seq
	})
}

// matchSignalFilter 判断单条信号是否满足筛选条件（内存/Redis 等无原生查询的存储复用）
func matchSignalFilter(sig model.Signal, f SignalFilter) bool {
	if f.MasterID != "" && sig.MasterID != f.MasterID {
		return false
	}
	if f.Ticket != 0 && sig.Ticket != f.Ticket {
		return false
	}
	if f.Type != "" && sig.Type != f.Type {
		return false
	}
	if f.Status != "" && sig.Status != f.Status {
		return false
	}
	if !f.StartTime.IsZero() && sig.CreatedAt.Before(f.StartTime) {
		return false
	}
	if !f.EndTime.IsZero() && sig.CreatedAt.After(f.EndTime) {
		return false
	}
	return true
}
