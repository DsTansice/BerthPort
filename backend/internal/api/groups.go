package api

import (
	"github.com/gin-gonic/gin"

	"berthport/internal/service"
)

func (s *Server) registerTagsAndGroups(r *gin.RouterGroup) {
	r.GET("/tags", s.listTags)
	r.POST("/tags", s.createTag)
	r.PUT("/tags/:id", s.updateTag)
	r.DELETE("/tags/:id", s.deleteTag)

	r.GET("/groups", s.listGroups)
	r.POST("/groups", s.createGroup)
	r.GET("/groups/:id", s.getGroup)
	r.PUT("/groups/:id", s.updateGroup)
	r.DELETE("/groups/:id", s.deleteGroup)
	r.GET("/groups/:id/members", s.groupMembers)
	r.PUT("/groups/:id/members", s.setGroupMembers)
	r.PUT("/groups/:id/selected", s.selectGroupNode)
}

func (s *Server) listTags(c *gin.Context) {
	tags, err := s.svc.ListTags()
	respond(c, tags, err)
}

func (s *Server) createTag(c *gin.Context) {
	var in service.TagInput
	if !bind(c, &in) {
		return
	}
	tag, err := s.svc.CreateTag(in)
	respond(c, tag, err)
}

func (s *Server) updateTag(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.TagInput
	if !bind(c, &in) {
		return
	}
	tag, err := s.svc.UpdateTag(id, in)
	respond(c, tag, err)
}

func (s *Server) deleteTag(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	respond(c, nil, s.svc.DeleteTag(id))
}

func (s *Server) listGroups(c *gin.Context) {
	groups, err := s.svc.ListGroups()
	respond(c, groups, err)
}

func (s *Server) getGroup(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	group, err := s.svc.GetGroup(id)
	respond(c, group, err)
}

func (s *Server) createGroup(c *gin.Context) {
	var in service.GroupInput
	if !bind(c, &in) {
		return
	}
	group, err := s.svc.CreateGroup(in)
	respond(c, group, err)
}

func (s *Server) updateGroup(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.GroupInput
	if !bind(c, &in) {
		return
	}
	group, err := s.svc.UpdateGroup(id, in)
	respond(c, group, err)
}

func (s *Server) deleteGroup(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ports, err := s.svc.DeleteGroup(id)
	respond(c, gin.H{"deleted_ports": ports}, err)
}

func (s *Server) groupMembers(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	members, err := s.svc.GroupMembers(id)
	respond(c, members, err)
}

func (s *Server) setGroupMembers(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		NodeIDs []uint `json:"node_ids"`
	}
	if !bind(c, &in) {
		return
	}
	respond(c, nil, s.svc.SetGroupMembers(id, in.NodeIDs))
}

func (s *Server) selectGroupNode(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		NodeID uint `json:"node_id" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	respond(c, nil, s.svc.SelectGroupNode(id, in.NodeID))
}
