package api

import (
	"github.com/gin-gonic/gin"

	"berthport/internal/service"
)

func (s *Server) registerNodes(r *gin.RouterGroup) {
	r.GET("/nodes", s.listNodes)
	r.POST("/nodes", s.createNode)
	r.POST("/nodes/batch", s.batchNodes)
	r.POST("/nodes/export", s.exportNodes)
	r.GET("/nodes/:id", s.getNode)
	r.PUT("/nodes/:id", s.updateNode)
	r.DELETE("/nodes/:id", s.deleteNode)
	r.GET("/nodes/:id/impact", s.nodeImpact)
	r.GET("/nodes/:id/share", s.shareNode)
}

func (s *Server) listNodes(c *gin.Context) {
	var q service.NodeQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := s.svc.ListNodes(q)
	respond(c, page, err)
}

func (s *Server) getNode(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	node, err := s.svc.GetNode(id, c.Query("reveal") == "true")
	respond(c, node, err)
}

func (s *Server) createNode(c *gin.Context) {
	var in service.NodeInput
	if !bind(c, &in) {
		return
	}
	node, err := s.svc.CreateNode(in)
	respond(c, node, err)
}

func (s *Server) updateNode(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.NodeInput
	if !bind(c, &in) {
		return
	}
	node, err := s.svc.UpdateNode(id, in)
	respond(c, node, err)
}

func (s *Server) deleteNode(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if _, err := s.svc.GetNode(id, false); err != nil {
		FailErr(c, err)
		return
	}
	ports, err := s.svc.DeleteNodes([]uint{id})
	respond(c, gin.H{"deleted_ports": ports}, err)
}

func (s *Server) nodeImpact(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	impact, err := s.svc.NodeImpact([]uint{id})
	respond(c, impact, err)
}

func (s *Server) batchNodes(c *gin.Context) {
	var in service.NodeBatch
	if !bind(c, &in) {
		return
	}
	respond(c, nil, s.svc.BatchNodes(in))
}

func (s *Server) exportNodes(c *gin.Context) {
	var in struct {
		IDs    []uint `json:"ids"`
		Format string `json:"format"`
	}
	if !bind(c, &in) {
		return
	}
	text, err := s.svc.ExportNodes(in.IDs, in.Format)
	respond(c, gin.H{"content": text}, err)
}

func (s *Server) shareNode(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	uri, original, err := s.svc.NodeShareURI(id)
	respond(c, gin.H{"uri": uri, "original": original}, err)
}
