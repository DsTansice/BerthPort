package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"berthport/internal/service"
)

const sessionCookie = "bp_session"

func (s *Server) registerAuth(r *gin.RouterGroup) {
	r.GET("/auth/status", s.authStatus)
	r.POST("/auth/login", s.login)
	r.POST("/auth/logout", s.logout)
	r.PUT("/auth/password", s.setPassword)
}

// authMiddleware 设置了密码时要求登录；未设置密码且管理后台对外开放时，只允许访问认证接口
func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/v1/auth/") || path == "/api/v1/healthz" {
			c.Next()
			return
		}
		// 桌面端只有本机窗口能访问（正式版不监听端口），不需要登录
		if s.desktop != nil {
			c.Next()
			return
		}
		if !s.svc.PasswordEnabled() {
			if s.cfg.IsLocalOnly() {
				c.Next()
				return
			}
			Fail(c, http.StatusUnauthorized, CodeUnauthed, "管理后台已对外开放，请先设置管理员密码")
			return
		}
		if token, err := c.Cookie(sessionCookie); err == nil && s.svc.VerifySession(token) {
			c.Next()
			return
		}
		Fail(c, http.StatusUnauthorized, CodeUnauthed, "请先登录")
	}
}

func (s *Server) authStatus(c *gin.Context) {
	enabled := s.svc.PasswordEnabled()
	if s.desktop != nil {
		OK(c, gin.H{
			"password_enabled": enabled,
			"logged_in":        true,
			"local_only":       true,
			"setup_required":   false,
			"desktop":          true,
		})
		return
	}
	loggedIn := !enabled && s.cfg.IsLocalOnly()
	if enabled {
		if token, err := c.Cookie(sessionCookie); err == nil {
			loggedIn = s.svc.VerifySession(token)
		}
	}
	OK(c, gin.H{
		"password_enabled": enabled,
		"logged_in":        loggedIn,
		"local_only":       s.cfg.IsLocalOnly(),
		"setup_required":   !enabled && !s.cfg.IsLocalOnly(),
		"desktop":          false,
	})
}

func (s *Server) login(c *gin.Context) {
	var in struct {
		Password string `json:"password"`
	}
	if !bind(c, &in) {
		return
	}
	token, err := s.svc.Login(in.Password)
	if err != nil {
		Fail(c, http.StatusUnauthorized, CodeUnauthed, err.Error())
		return
	}
	s.setSessionCookie(c, token, int(service.SessionTTL.Seconds()))
	OK(c, nil)
}

func (s *Server) logout(c *gin.Context) {
	s.setSessionCookie(c, "", -1)
	OK(c, nil)
}

// setPassword 已有密码时需旧密码；首次设置时，若后台对外开放则只允许从本机设置
func (s *Server) setPassword(c *gin.Context) {
	var in struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !bind(c, &in) {
		return
	}
	if !s.svc.PasswordEnabled() && !s.cfg.IsLocalOnly() && !isLoopback(c.ClientIP()) {
		Fail(c, http.StatusForbidden, CodeUnauthed, "首次设置密码只能在本机进行，或通过环境变量 BERTHPORT_ADMIN_PASSWORD 设置")
		return
	}
	if err := s.svc.SetPassword(in.OldPassword, in.NewPassword); err != nil {
		FailErr(c, err)
		return
	}
	// 修改密码后旧会话失效，直接为当前用户签发新会话
	if in.NewPassword != "" {
		if token, err := s.svc.Login(in.NewPassword); err == nil {
			s.setSessionCookie(c, token, int(service.SessionTTL.Seconds()))
		}
	} else {
		s.setSessionCookie(c, "", -1)
	}
	OK(c, nil)
}

func (s *Server) setSessionCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, value, maxAge, "/", "", c.Request.TLS != nil, true)
}

func isLoopback(ip string) bool {
	parsed := net.ParseIP(ip)
	return parsed != nil && parsed.IsLoopback()
}
