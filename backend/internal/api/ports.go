package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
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

	r.GET("/ws", s.websocket)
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

// websocket 推送内核日志和状态。连接建立后先发送当前状态
func (s *Server) websocket(c *gin.Context) {
	conn, err := websocket.Accept(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx := conn.CloseRead(c.Request.Context())
	events, cancel := s.svc.CoreManager().Subscribe()
	defer cancel()

	send := func(ev core.Event) error {
		wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
		defer wcancel()
		return wsjson.Write(wctx, conn, ev)
	}
	if send(core.Event{Type: core.EventStatus, Data: s.svc.CoreManager().Status()}) != nil {
		return
	}

	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			conn.Close(websocket.StatusNormalClosure, "")
			return
		case <-ping.C:
			if conn.Ping(ctx) != nil {
				return
			}
		case ev, ok := <-events:
			if !ok || send(ev) != nil {
				return
			}
		}
	}
}
