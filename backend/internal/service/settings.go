package service

import (
	"encoding/json"

	"gorm.io/gorm/clause"

	"berthport/internal/store"
)

// 设置项 key，默认值见 settingDefaults
const (
	SetCoreKind          = "core.kind"
	SetCoreSingBoxPath   = "core.singbox_path"
	SetCoreLogLevel      = "core.log_level"
	SetPortRange         = "port.range"
	SetPortListenLAN     = "port.listen_lan"
	SetPortRequireAuth   = "port.require_auth_on_lan"
	SetTestURL           = "test.url"
	SetTestTimeoutMs     = "test.timeout_ms"
	SetSubDefaultUA      = "sub.default_ua"
	SetSubDefaultMinutes = "sub.default_interval_min"
	SetUITheme           = "ui.theme"
)

var settingDefaults = map[string]any{
	SetCoreKind:          "mihomo",
	SetCoreSingBoxPath:   "",
	SetCoreLogLevel:      "info",
	SetPortRange:         []int{20000, 29999},
	SetPortListenLAN:     false,
	SetPortRequireAuth:   true,
	SetTestURL:           "https://www.gstatic.com/generate_204",
	SetTestTimeoutMs:     5000,
	SetSubDefaultUA:      "clash.meta",
	SetSubDefaultMinutes: 720,
	SetUITheme:           map[string]any{"name": "default", "mode": "system"},
}

// Settings 返回全部设置（数据库值覆盖默认值）
func (s *Service) Settings() (map[string]any, error) {
	out := make(map[string]any, len(settingDefaults))
	for k, v := range settingDefaults {
		out[k] = v
	}
	var rows []store.Setting
	if err := s.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if _, known := settingDefaults[r.Key]; !known {
			continue
		}
		var v any
		if json.Unmarshal([]byte(r.Value), &v) == nil {
			out[r.Key] = v
		}
	}
	return out, nil
}

// UpdateSettings 部分更新，只接受已知的 key
func (s *Service) UpdateSettings(patch map[string]any) error {
	rows := make([]store.Setting, 0, len(patch))
	for k, v := range patch {
		if _, known := settingDefaults[k]; !known {
			return errInvalid("未知的设置项: %s", k)
		}
		b, err := json.Marshal(v)
		if err != nil {
			return errInvalid("设置项 %s 的值无效", k)
		}
		rows = append(rows, store.Setting{Key: k, Value: string(b)})
	}
	if len(rows) == 0 {
		return nil
	}
	err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&rows).Error
	if err == nil {
		s.changed()
	}
	return err
}

// setting 读取单个设置并解码到 dst；不存在或解码失败时使用默认值
func (s *Service) setting(key string, dst any) {
	var row store.Setting
	if err := s.db.Where("name = ?", key).Limit(1).Find(&row).Error; err == nil && row.Key != "" {
		if json.Unmarshal([]byte(row.Value), dst) == nil {
			return
		}
	}
	b, _ := json.Marshal(settingDefaults[key])
	_ = json.Unmarshal(b, dst)
}

func (s *Service) settingString(key string) string {
	var v string
	s.setting(key, &v)
	return v
}

func (s *Service) settingInt(key string) int {
	var v int
	s.setting(key, &v)
	return v
}
