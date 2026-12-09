package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"ecopytick/internal/metrics"
	"ecopytick/internal/model"
)

// Stream GET /api/v1/stream  （PRD A-02 6.2，SSE）
func (h *Handlers) Stream(c *gin.Context) {
	claims := claimsOf(c)
	slaveID := claims.Sub

	topics := resolveTopics(c, h, slaveID, claims.Role)

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteString("retry: 3000\n\n")
	c.Writer.Flush()

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}

	ctx := c.Request.Context()
	var mu sync.Mutex
	var wg sync.WaitGroup
	writeEvent := func(sig model.Signal) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(c.Writer, "event: trade\nid: %s\ndata: %s\n\n", sig.SignalID, mustJSON(sig))
		flusher.Flush()
	}

	// 支持断线重连用 Last-Event-ID
	lastID := c.GetHeader("Last-Event-ID")
	if lastID != "" {
		// 推送缓冲中晚于 lastID 的信号，避免遗漏
		for _, t := range topics {
			if sig := h.svc.FirstAfter(t, lastID); sig != nil {
				writeEvent(*sig)
			}
		}
	}

	for _, t := range topics {
		ch, unsub := h.svc.Subscribe(t, "sse-"+slaveID+"-"+t)
		wg.Add(1)
		go func(ch <-chan model.Signal, unsub func()) {
			defer wg.Done()
			defer unsub()
			for {
				select {
				case <-ctx.Done():
					return
				case sig, ok := <-ch:
					if !ok {
						return
					}
					writeEvent(sig)
				}
			}
		}(ch, unsub)
	}

	metrics.SlavesOnline.Inc()
	defer metrics.SlavesOnline.Dec()

	<-ctx.Done()
	wg.Wait()
}

// Poll GET /api/v1/signals/poll  （PRD A-02 6.3，长轮询）
func (h *Handlers) Poll(c *gin.Context) {
	claims := claimsOf(c)
	slaveID := claims.Sub

	topics := resolveTopics(c, h, slaveID, claims.Role)
	topic := c.Query("topic")
	if topic == "" && len(topics) > 0 {
		topic = topics[0]
	}
	if topic == "" {
		c.Status(http.StatusNoContent)
		return
	}

	since := c.Query("since")
	timeout := 30 * time.Second
	if v := c.Query("timeout"); v != "" {
		if n, err := time.ParseDuration(v + "s"); err == nil && n > 0 {
			timeout = n
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()

	sig, err := h.svc.Poll(ctx, topic, since, timeout)
	if err != nil && err != context.DeadlineExceeded {
		if err == context.Canceled {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if sig == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, sig)
}

// resolveTopics 计算 Slave 应订阅的 topic；Slave 仅允许其复制关系中的 Master
func resolveTopics(c *gin.Context, h *Handlers, slaveID string, role model.Role) []string {
	if q := c.Query("topics"); q != "" {
		requested := strings.Split(q, ",")
		if role == model.RoleSlave {
			allowed, _ := h.svc.TopicsForSlave(c.Request.Context(), slaveID)
			return intersect(requested, allowed)
		}
		return requested
	}
	if role == model.RoleSlave {
		topics, _ := h.svc.TopicsForSlave(c.Request.Context(), slaveID)
		return topics
	}
	return nil
}

func intersect(a, b []string) []string {
	set := map[string]bool{}
	for _, x := range b {
		set[x] = true
	}
	out := make([]string, 0)
	for _, x := range a {
		if set[x] {
			out = append(out, x)
		}
	}
	return out
}
