package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"berthport/internal/core"
	"berthport/internal/service"
)

func (s *Server) registerPortsAndCore(r *gin.RouterGroup) {
	r.GET("/ports", s.listPorts)
	r.POST("/ports", s.createPort)
	r.POST("/ports/batch", s.batchPorts)
	r.POST("/ports/batch-create", s.batchCreatePorts)
	r.GET("/ports/suggest", s.suggestPort)
	r.GET("/ports/check", s.checkPort)
	r.GET("/ports/:id", s.getPort)
	r.PUT("/ports/:id", s.updatePort)
	r.DELETE("/ports/:id", s.deletePort)
	r.POST("/ports/:id/test", s.testPort)

	r.POST("/nodes/test-delay", s.testNodesDelay)
	r.POST("/groups/:id/test-delay", s.testGroupDelay)

	r.GET("/core/status", s.coreStatus)
	r.POST("/core/restart", s.coreRestart)
	r.GET("/core/compat", s.coreCompat)
	r.PUT("/core/kind", s.coreSwitch)
	r.GET("/core/singbox/check", s.singBoxCheck)
	r.GET("/core/logs", s.coreLogs)

	r.GET("/events", s.events)
}

func (s *Server) listPorts(c *gin.Context) {
	ports, err := s.svc.ListPorts()
	respond(c, ports, err)
}

func (s *Server) getPort(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	port, err := s.svc.GetPort(id)
	respond(c, port, err)
}

func (s *Server) createPort(c *gin.Context) {
	var in service.PortInput
	if !bind(c, &in) {
		return
	}
	port, err := s.svc.CreatePort(in)
	respond(c, port, err)
}

func (s *Server) updatePort(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.PortInput
	if !bind(c, &in) {
		return
	}
	port, err := s.svc.UpdatePort(id, in)
	respond(c, port, err)
}

func (s *Server) deletePort(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if _, err := s.svc.GetPort(id); err != nil {
		FailErr(c, err)
		return
	}
	respond(c, nil, s.svc.DeletePorts([]uint{id}))
}

func (s *Server) batchPorts(c *gin.Context) {
	var in struct {
		IDs    []uint `json:"ids"`
		Action string `json:"action"`
	}
	if !bind(c, &in) {
		return
	}
	switch in.Action {
	case "enable", "disable":
		respond(c, nil, s.svc.SetPortsEnabled(in.IDs, in.Action == "enable"))
	case "delete":
		respond(c, nil, s.svc.DeletePorts(in.IDs))
	default:
		Fail(c, http.StatusBadRequest, CodeBadRequest, "未知的批量操作: "+in.Action)
	}
}

func (s *Server) batchCreatePorts(c *gin.Context) {
	var in service.PortBatchCreate
	if !bind(c, &in) {
		return
	}
	ports, err := s.svc.BatchCreatePorts(in)
	respond(c, ports, err)
}

func (s *Server) suggestPort(c *gin.Context) {
	port, err := s.svc.SuggestPort(nil)
	respond(c, gin.H{"port": port}, err)
}

func (s *Server) checkPort(c *gin.Context) {
	port, err := strconv.Atoi(c.Query("port"))
	if err != nil {
		Fail(c, http.StatusBadRequest, CodeBadRequest, "无效的端口")
		return
	}
	exclude, _ := strconv.ParseUint(c.Query("exclude_id"), 10, 64)
	if err := s.svc.CheckPort(port, uint(exclude)); err != nil {
		OK(c, gin.H{"available": false, "reason": err.Error()})
		return
	}
	OK(c, gin.H{"available": true})
}

func (s *Server) testPort(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	res, err := s.svc.TestPort(c.Request.Context(), id)
	respond(c, res, err)
}

func (s *Server) testNodesDelay(c *gin.Context) {
	var in struct {
		IDs []uint `json:"ids"`
	}
	if !bind(c, &in) {
		return
	}
	res, err := s.svc.TestNodesDelay(c.Request.Context(), in.IDs)
	respond(c, res, err)
}

func (s *Server) testGroupDelay(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	res, err := s.svc.TestGroupDelay(c.Request.Context(), id)
	respond(c, res, err)
}

func (s *Server) coreStatus(c *gin.Context) {
	OK(c, s.svc.CoreManager().Status())
}

func (s *Server) coreRestart(c *gin.Context) {
	if err := s.svc.CoreManager().Restart(c.Request.Context()); err != nil {
		Fail(c, http.StatusServiceUnavailable, CodeCoreError, err.Error())
		return
	}
	OK(c, s.svc.CoreManager().Status())
}

func (s *Server) coreCompat(c *gin.Context) {
	kind, err := core.ParseKind(c.Query("kind"))
	if err != nil {
		Fail(c, http.StatusBadRequest, CodeBadRequest, err.Error())
		return
	}
	report, err := s.svc.CoreCompat(core.CapabilitiesOf(kind), kind)
	respond(c, report, err)
}

func (s *Server) coreSwitch(c *gin.Context) {
	var in struct {
		Kind string `json:"kind" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	if err := s.svc.SwitchCore(c.Request.Context(), in.Kind); err != nil {
		FailErr(c, err)
		return
	}
	OK(c, s.svc.CoreManager().Status())
}

func (s *Server) singBoxCheck(c *gin.Context) {
	path := c.Query("path")
	if path == "" {
		path = s.svc.SingBoxPath()
	}
	version, err := core.SingBoxVersion(c.Request.Context(), path)
	if err != nil {
		OK(c, gin.H{"ok": false, "path": path, "error": err.Error()})
		return
	}
	OK(c, gin.H{"ok": true, "path": path, "version": version})
}

func (s *Server) coreLogs(c *gin.Context) {
	OK(c, s.svc.CoreManager().RecentLogs())
}

// eventsHeartbeat 心跳间隔：让代理和客户端知道连接仍然存活
const eventsHeartbeat = 20 * time.Second

// events 以 SSE 格式（text/event-stream）流式推送内核状态和日志，连接建立后先发送当前状态。
// 网页版通过 HTTP、桌面端通过 mygo:// 协议读取；客户端断开后结束
func (s *Server) events(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	// 关闭 Nginx 等反向代理的响应缓冲，否则事件会攒批到达
	h.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	events, cancel := s.svc.CoreManager().Subscribe()
	defer cancel()

	send := func(ev core.Event) bool {
		b, err := json.Marshal(ev)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", b); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}
	if !send(core.Event{Type: core.EventStatus, Data: s.svc.CoreManager().Status()}) {
		return
	}

	ctx := c.Request.Context()
	heartbeat := time.NewTicker(eventsHeartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			// 以冒号开头的行是 SSE 注释，客户端忽略
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case ev, ok := <-events:
			if !ok || !send(ev) {
				return
			}
		}
	}
}
