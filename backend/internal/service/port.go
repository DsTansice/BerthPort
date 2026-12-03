package service

import (
	"context"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"berthport/internal/core"
	"berthport/internal/store"
)

type PortInput struct {
	Name       string `json:"name"`
	Port       int    `json:"port"` // 0 表示随机分配
	TargetType string `json:"target_type"`
	TargetID   uint   `json:"target_id"`
	ListenLAN  *bool  `json:"listen_lan"`
	AuthUser   string `json:"auth_user"`
	AuthPass   string `json:"auth_pass"`
	UDP        *bool  `json:"udp"`
	Enabled    *bool  `json:"enabled"`
}

type PortView struct {
	store.PortBinding
	TargetName       string         `json:"target_name"`
	EffectiveLAN     bool           `json:"effective_lan"`
	Status           core.PortState `json:"status"`
	ProxyHTTP        string         `json:"proxy_http"`
	ProxySOCKS5      string         `json:"proxy_socks5"`
	GroupNowNodeID   uint           `json:"group_now_node_id,omitempty"`
	GroupNowNodeName string         `json:"group_now_node_name,omitempty"`
}

func (s *Service) portRange() (int, int) {
	var r []int
	s.setting(SetPortRange, &r)
	if len(r) != 2 || r[0] < 1024 || r[1] > 65535 || r[0] > r[1] {
		return 20000, 29999
	}
	return r[0], r[1]
}

// portFree 检查系统上该端口当前是否空闲
func portFree(port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// CheckPort 检查端口能否用于新的绑定；excludeID 为编辑时的自身 ID
func (s *Service) CheckPort(port int, excludeID uint) error {
	if port < 1024 || port > 65535 {
		return errInvalid("端口必须在 1024-65535 之间")
	}
	if s.reserved[port] {
		return errConflict("端口 %d 已被 BerthPort 自身使用", port)
	}
	var b store.PortBinding
	if err := s.db.Where("port = ? AND id <> ?", port, excludeID).Limit(1).Find(&b).Error; err != nil {
		return err
	}
	if b.ID != 0 {
		return errConflict("端口 %d 已被其他绑定使用", port)
	}
	// 编辑时端口未变，内核正占用它，无需再检查
	if excludeID != 0 {
		var self store.PortBinding
		if s.db.First(&self, excludeID).Error == nil && self.Port == port {
			return nil
		}
	}
	if !portFree(port) {
		return errConflict("端口 %d 已被系统中的其他程序占用", port)
	}
	return nil
}

// SuggestPort 在配置的范围内随机挑选一个可用端口
func (s *Service) SuggestPort(exclude map[int]bool) (int, error) {
	lo, hi := s.portRange()
	var used []int
	if err := s.db.Model(&store.PortBinding{}).Pluck("port", &used).Error; err != nil {
		return 0, err
	}
	taken := map[int]bool{}
	for _, p := range used {
		taken[p] = true
	}
	for p := range exclude {
		taken[p] = true
	}
	for p := range s.reserved {
		taken[p] = true
	}

	span := hi - lo + 1
	for range min(span, 200) {
		p := lo + rand.IntN(span)
		if !taken[p] && portFree(p) {
			return p, nil
		}
		taken[p] = true
	}
	// 随机多次未命中时顺序查找
	for p := lo; p <= hi; p++ {
		if !taken[p] && portFree(p) {
			return p, nil
		}
	}
	return 0, errConflict("端口范围 %d-%d 内没有可用端口", lo, hi)
}

func (s *Service) checkTarget(targetType string, targetID uint) error {
	switch targetType {
	case store.TargetNode:
		_, err := s.getNode(targetID)
		return err
	case store.TargetGroup:
		_, err := s.getGroup(targetID)
		return err
	}
	return errInvalid("绑定目标类型必须是 node 或 group")
}

func (s *Service) validatePort(in *PortInput, excludeID uint) error {
	in.Name = strings.TrimSpace(in.Name)
	in.AuthUser = strings.TrimSpace(in.AuthUser)
	if err := s.checkTarget(in.TargetType, in.TargetID); err != nil {
		return err
	}
	if (in.AuthUser == "") != (in.AuthPass == "") {
		return errInvalid("用户名和密码需要同时填写")
	}
	if strings.ContainsAny(in.AuthUser, ":@") {
		return errInvalid("用户名不能包含 : 或 @")
	}

	var lanDefault, requireAuth bool
	s.setting(SetPortListenLAN, &lanDefault)
	s.setting(SetPortRequireAuth, &requireAuth)
	lan := lanDefault
	if in.ListenLAN != nil {
		lan = *in.ListenLAN
	}
	if lan && requireAuth && in.AuthUser == "" {
		return errInvalid("开放局域网的端口必须设置用户名和密码")
	}

	if in.Port == 0 {
		p, err := s.SuggestPort(nil)
		if err != nil {
			return err
		}
		in.Port = p
		return nil
	}
	return s.CheckPort(in.Port, excludeID)
}

func (s *Service) CreatePort(in PortInput) (*PortView, error) {
	if err := s.validatePort(&in, 0); err != nil {
		return nil, err
	}
	b := store.PortBinding{
		Name: in.Name, Port: in.Port, TargetType: in.TargetType, TargetID: in.TargetID,
		ListenLAN: in.ListenLAN, AuthUser: in.AuthUser, AuthPass: in.AuthPass,
		UDP: in.UDP == nil || *in.UDP, Enabled: in.Enabled == nil || *in.Enabled,
	}
	if err := s.db.Create(&b).Error; err != nil {
		return nil, err
	}
	s.changed()
	return s.GetPort(b.ID)
}

func (s *Service) UpdatePort(id uint, in PortInput) (*PortView, error) {
	var b store.PortBinding
	if err := s.db.First(&b, id).Error; err != nil {
		return nil, notFoundOr(err, "端口绑定")
	}
	if in.AuthPass == MaskValue {
		in.AuthPass = b.AuthPass
	}
	if err := s.validatePort(&in, id); err != nil {
		return nil, err
	}
	cols := map[string]any{
		"name": in.Name, "port": in.Port, "target_type": in.TargetType, "target_id": in.TargetID,
		"listen_lan": in.ListenLAN, "auth_user": in.AuthUser, "auth_pass": in.AuthPass,
	}
	if in.UDP != nil {
		cols["udp"] = *in.UDP
	}
	if in.Enabled != nil {
		cols["enabled"] = *in.Enabled
	}
	if err := s.db.Model(&b).Updates(cols).Error; err != nil {
		return nil, err
	}
	s.changed()
	return s.GetPort(id)
}

func (s *Service) DeletePorts(ids []uint) error {
	if len(ids) == 0 {
		return errInvalid("未选择端口")
	}
	if err := s.db.Delete(&store.PortBinding{}, ids).Error; err != nil {
		return err
	}
	s.changed()
	return nil
}

func (s *Service) SetPortsEnabled(ids []uint, enabled bool) error {
	if len(ids) == 0 {
		return errInvalid("未选择端口")
	}
	if err := s.db.Model(&store.PortBinding{}).Where("id IN ?", ids).Update("enabled", enabled).Error; err != nil {
		return err
	}
	s.changed()
	return nil
}

// PortBatchCreate 批量为节点或分组分配端口
type PortBatchCreate struct {
	TargetType string `json:"target_type"`
	TargetIDs  []uint `json:"target_ids"`
	Mode       string `json:"mode"` // random / sequential
	StartPort  int    `json:"start_port"`
	ListenLAN  *bool  `json:"listen_lan"`
	AuthUser   string `json:"auth_user"`
	AuthPass   string `json:"auth_pass"`
}

func (s *Service) BatchCreatePorts(in PortBatchCreate) ([]PortView, error) {
	ids := uniq(in.TargetIDs)
	if len(ids) == 0 {
		return nil, errInvalid("未选择绑定目标")
	}
	if in.Mode != "random" && in.Mode != "sequential" {
		return nil, errInvalid("分配方式必须是 random 或 sequential")
	}
	if in.Mode == "sequential" && (in.StartPort < 1024 || in.StartPort > 65535) {
		return nil, errInvalid("起始端口必须在 1024-65535 之间")
	}

	// 先确定全部端口再统一写入，任一失败则整体不保存
	picked := map[int]bool{}
	inputs := make([]PortInput, 0, len(ids))
	next := in.StartPort
	for _, id := range ids {
		pi := PortInput{TargetType: in.TargetType, TargetID: id, ListenLAN: in.ListenLAN, AuthUser: in.AuthUser, AuthPass: in.AuthPass}
		if in.Mode == "random" {
			p, err := s.SuggestPort(picked)
			if err != nil {
				return nil, err
			}
			pi.Port = p
		} else {
			for ; next <= 65535; next++ {
				if !picked[next] && s.CheckPort(next, 0) == nil {
					break
				}
			}
			if next > 65535 {
				return nil, errConflict("从 %d 开始没有足够的可用端口", in.StartPort)
			}
			pi.Port = next
			next++
		}
		if err := s.validatePort(&pi, 0); err != nil {
			return nil, err
		}
		picked[pi.Port] = true
		inputs = append(inputs, pi)
	}

	created := make([]uint, 0, len(inputs))
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, pi := range inputs {
			b := store.PortBinding{
				Port: pi.Port, TargetType: pi.TargetType, TargetID: pi.TargetID, ListenLAN: pi.ListenLAN,
				AuthUser: pi.AuthUser, AuthPass: pi.AuthPass, UDP: true, Enabled: true,
			}
			if err := tx.Create(&b).Error; err != nil {
				return err
			}
			created = append(created, b.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.changed()

	var bindings []store.PortBinding
	if err := s.db.Where("id IN ?", created).Order("port").Find(&bindings).Error; err != nil {
		return nil, err
	}
	return s.portViews(bindings)
}

func (s *Service) GetPort(id uint) (*PortView, error) {
	var b store.PortBinding
	if err := s.db.First(&b, id).Error; err != nil {
		return nil, notFoundOr(err, "端口绑定")
	}
	views, err := s.portViews([]store.PortBinding{b})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) ListPorts() ([]PortView, error) {
	var bindings []store.PortBinding
	if err := s.db.Order("port").Find(&bindings).Error; err != nil {
		return nil, err
	}
	return s.portViews(bindings)
}

func (s *Service) portViews(bindings []store.PortBinding) ([]PortView, error) {
	var nodeIDs, groupIDs []uint
	for _, b := range bindings {
		if b.TargetType == store.TargetNode {
			nodeIDs = append(nodeIDs, b.TargetID)
		} else {
			groupIDs = append(groupIDs, b.TargetID)
		}
	}
	names := map[string]string{}
	var rows []struct {
		ID   uint
		Name string
	}
	if len(nodeIDs) > 0 {
		if err := s.db.Model(&store.Node{}).Select("id, name").Where("id IN ?", nodeIDs).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			names["node:"+strconv.Itoa(int(r.ID))] = r.Name
		}
	}
	if len(groupIDs) > 0 {
		rows = nil
		if err := s.db.Model(&store.ProxyGroup{}).Select("id, name").Where("id IN ?", groupIDs).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			names["group:"+strconv.Itoa(int(r.ID))] = r.Name
		}
	}

	var status core.Status
	if s.core != nil {
		status = s.core.Status()
	}
	var lanDefault bool
	s.setting(SetPortListenLAN, &lanDefault)

	views := make([]PortView, len(bindings))
	for i, b := range bindings {
		_, lan := s.listenAddr(&b, lanDefault)
		v := PortView{
			PortBinding:  b,
			TargetName:   names[b.TargetType+":"+strconv.Itoa(int(b.TargetID))],
			EffectiveLAN: lan,
			Status:       status.Ports[b.ID],
		}
		if v.Status.State == "" {
			v.Status = core.PortState{State: core.PortPending}
			if !b.Enabled {
				v.Status = core.PortState{State: core.PortDisabled}
			}
		}
		if b.TargetType == store.TargetGroup {
			if g, ok := status.Groups[b.TargetID]; ok {
				v.GroupNowNodeID = g.Now
				if n, err := s.getNode(g.Now); err == nil {
					v.GroupNowNodeName = n.Name
				}
			}
		}
		userinfo := ""
		if b.AuthUser != "" {
			userinfo = url.UserPassword(b.AuthUser, b.AuthPass).String() + "@"
		}
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(b.Port))
		v.ProxyHTTP = "http://" + userinfo + addr
		v.ProxySOCKS5 = "socks5://" + userinfo + addr
		if b.AuthPass != "" {
			v.AuthPass = MaskValue
		}
		views[i] = v
	}
	return views, nil
}

// PortTestResult 通过本地端口访问测试地址的结果
type PortTestResult struct {
	OK      bool   `json:"ok"`
	DelayMs int    `json:"delay_ms"`
	Status  int    `json:"status"`
	Error   string `json:"error,omitempty"`
}

// TestPort 经由该本地端口（HTTP 代理方式）请求测试地址，验证整条链路
func (s *Service) TestPort(ctx context.Context, id uint) (*PortTestResult, error) {
	var b store.PortBinding
	if err := s.db.First(&b, id).Error; err != nil {
		return nil, notFoundOr(err, "端口绑定")
	}
	proxyURL := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(b.Port))}
	if b.AuthUser != "" {
		proxyURL.User = url.UserPassword(b.AuthUser, b.AuthPass)
	}
	timeout := time.Duration(s.settingInt(SetTestTimeoutMs)) * time.Millisecond
	client := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true},
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.settingString(SetTestURL), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return &PortTestResult{OK: false, DelayMs: -1, Error: err.Error()}, nil
	}
	resp.Body.Close()
	return &PortTestResult{OK: resp.StatusCode < 500, DelayMs: int(time.Since(start).Milliseconds()), Status: resp.StatusCode}, nil
}
