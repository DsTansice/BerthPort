package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"berthport/internal/service"
)

// 上传导入文件的大小上限
const maxImportBody = 10 << 20

func (s *Server) registerImportAndSubscriptions(r *gin.RouterGroup) {
	r.POST("/import/parse", s.parseImport)
	r.POST("/import/commit", s.commitImport)

	r.GET("/subscriptions", s.listSubscriptions)
	r.POST("/subscriptions", s.createSubscription)
	r.PUT("/subscriptions/:id", s.updateSubscription)
	r.DELETE("/subscriptions/:id", s.deleteSubscription)
	r.POST("/subscriptions/:id/refresh", s.refreshSubscription)
	r.POST("/subscriptions/:id/clean-stale", s.cleanStale)

	r.GET("/settings", s.getSettings)
	r.PUT("/settings", s.updateSettings)
}

// parseImport 支持两种提交方式：JSON {content} 或 multipart 文件字段 file
func (s *Server) parseImport(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBody)

	var content []byte
	if strings.HasPrefix(c.ContentType(), "multipart/") {
		file, err := c.FormFile("file")
		if err != nil {
			Fail(c, http.StatusBadRequest, CodeBadRequest, "缺少上传文件 file")
			return
		}
		f, err := file.Open()
		if err != nil {
			FailErr(c, err)
			return
		}
		defer f.Close()
		if content, err = io.ReadAll(f); err != nil {
			FailErr(c, err)
			return
		}
	} else {
		var in struct {
			Content string `json:"content"`
		}
		if !bind(c, &in) {
			return
		}
		content = []byte(in.Content)
	}

	preview, err := s.svc.ParseImport(content)
	respond(c, preview, err)
}

func (s *Server) commitImport(c *gin.Context) {
	var in service.ImportCommit
	if !bind(c, &in) {
		return
	}
	res, err := s.svc.CommitImport(in)
	respond(c, res, err)
}

func (s *Server) listSubscriptions(c *gin.Context) {
	subs, err := s.svc.ListSubscriptions()
	respond(c, subs, err)
}

func (s *Server) createSubscription(c *gin.Context) {
	var in service.SubscriptionInput
	if !bind(c, &in) {
		return
	}
	sub, res, err := s.svc.CreateSubscription(c.Request.Context(), in)
	respond(c, gin.H{"subscription": sub, "refresh": res}, err)
}

func (s *Server) updateSubscription(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.SubscriptionInput
	if !bind(c, &in) {
		return
	}
	sub, err := s.svc.UpdateSubscription(id, in)
	respond(c, sub, err)
}

func (s *Server) deleteSubscription(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	respond(c, nil, s.svc.DeleteSubscription(id, c.Query("delete_nodes") == "true"))
}

func (s *Server) refreshSubscription(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	res, err := s.svc.RefreshSubscription(c.Request.Context(), id)
	respond(c, res, err)
}

func (s *Server) cleanStale(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := s.svc.CleanStale(id)
	respond(c, gin.H{"deleted": n}, err)
}

func (s *Server) getSettings(c *gin.Context) {
	settings, err := s.svc.Settings()
	respond(c, settings, err)
}

func (s *Server) updateSettings(c *gin.Context) {
	var patch map[string]any
	if !bind(c, &patch) {
		return
	}
	if err := s.svc.UpdateSettings(patch); err != nil {
		FailErr(c, err)
		return
	}
	settings, err := s.svc.Settings()
	respond(c, settings, err)
}
