package service

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"berthport/internal/store"
)

type TagView struct {
	store.Tag
	NodeCount int64 `json:"node_count"`
}

type TagInput struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func onConflictIgnore() clause.Expression {
	return clause.OnConflict{DoNothing: true}
}

func (s *Service) ListTags() ([]TagView, error) {
	var views []TagView
	err := s.db.Model(&store.Tag{}).
		Select("tags.*, (SELECT COUNT(*) FROM node_tags WHERE node_tags.tag_id = tags.id) AS node_count").
		Order("tags.name").Scan(&views).Error
	return nonNil(views), err
}

func (s *Service) checkTagName(name string, excludeID uint) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errInvalid("标签名称不能为空")
	}
	if len([]rune(name)) > 64 {
		return "", errInvalid("标签名称不能超过 64 个字符")
	}
	var count int64
	if err := s.db.Model(&store.Tag{}).Where("name = ? AND id <> ?", name, excludeID).Count(&count).Error; err != nil {
		return "", err
	}
	if count > 0 {
		return "", errConflict("标签已存在: %s", name)
	}
	return name, nil
}

// 按名称新建标签时依次使用的颜色，与前端 TAG_COLORS 一致
var tagColors = []string{"#3b82f6", "#22c55e", "#ef4444", "#f59e0b", "#a855f7", "#06b6d4", "#ec4899", "#64748b"}

// ensureTagsTx 合并标签 ID 和标签名称：同名标签已存在则复用，否则新建
func ensureTagsTx(tx *gorm.DB, ids []uint, names []string) ([]uint, error) {
	out := append([]uint{}, ids...)
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if len([]rune(name)) > 64 {
			return nil, errInvalid("标签名称不能超过 64 个字符: %s", name)
		}
		var tag store.Tag
		if err := tx.Where("name = ?", name).Limit(1).Find(&tag).Error; err != nil {
			return nil, err
		}
		if tag.ID == 0 {
			var count int64
			if err := tx.Model(&store.Tag{}).Count(&count).Error; err != nil {
				return nil, err
			}
			tag = store.Tag{Name: name, Color: tagColors[int(count)%len(tagColors)]}
			if err := tx.Create(&tag).Error; err != nil {
				return nil, err
			}
		}
		out = append(out, tag.ID)
	}
	return uniq(out), nil
}

func (s *Service) CreateTag(in TagInput) (*store.Tag, error) {
	name, err := s.checkTagName(in.Name, 0)
	if err != nil {
		return nil, err
	}
	t := store.Tag{Name: name, Color: in.Color}
	if err := s.db.Create(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

// UpdateTag 改名不影响已打标签的节点、分组规则和订阅（都按 ID 关联）
func (s *Service) UpdateTag(id uint, in TagInput) (*store.Tag, error) {
	var t store.Tag
	if err := s.db.First(&t, id).Error; err != nil {
		return nil, notFoundOr(err, "标签")
	}
	name, err := s.checkTagName(in.Name, id)
	if err != nil {
		return nil, err
	}
	if err := s.db.Model(&t).Updates(map[string]any{"name": name, "color": in.Color}).Error; err != nil {
		return nil, err
	}
	t.Name, t.Color = name, in.Color
	return &t, nil
}

func (s *Service) DeleteTag(id uint) error {
	var t store.Tag
	if err := s.db.First(&t, id).Error; err != nil {
		return notFoundOr(err, "标签")
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tag_id = ?", id).Delete(&store.NodeTag{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&store.Subscription{}).Where("tag_id = ?", id).Update("tag_id", nil).Error; err != nil {
			return err
		}
		if err := removeTagFromRulesTx(tx, id); err != nil {
			return err
		}
		return tx.Delete(&t).Error
	})
	if err != nil {
		return err
	}
	s.changed()
	return nil
}

// removeTagFromRulesTx 从各分组自动规则的 tag_ids 中移除该标签
func removeTagFromRulesTx(tx *gorm.DB, tagID uint) error {
	var groups []store.ProxyGroup
	if err := tx.Where("auto_rule IS NOT NULL").Find(&groups).Error; err != nil {
		return err
	}
	for _, g := range groups {
		rule := parseRule(g.AutoRule)
		if rule == nil {
			continue
		}
		kept := rule.TagIDs[:0]
		for _, t := range rule.TagIDs {
			if t != tagID {
				kept = append(kept, t)
			}
		}
		if len(kept) == len(rule.TagIDs) {
			continue
		}
		rule.TagIDs = kept
		b, _ := json.Marshal(rule)
		if err := tx.Model(&store.ProxyGroup{}).Where("id = ?", g.ID).Update("auto_rule", b).Error; err != nil {
			return err
		}
	}
	return nil
}
