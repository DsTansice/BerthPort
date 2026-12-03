package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/clause"

	"berthport/internal/store"
)

// 内部设置项：不在 settingDefaults 中，不会通过设置接口读写
const (
	keyAdminPassword = "admin.password_hash"
	keySessionSecret = "admin.session_secret"
)

const SessionTTL = 7 * 24 * time.Hour

func (s *Service) rawSetting(key string) string {
	var row store.Setting
	if err := s.db.Where("name = ?", key).Limit(1).Find(&row).Error; err != nil {
		return ""
	}
	return row.Value
}

func (s *Service) setRawSetting(key, value string) error {
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&store.Setting{Key: key, Value: value}).Error
}

func (s *Service) PasswordEnabled() bool {
	return s.rawSetting(keyAdminPassword) != ""
}

// SetPassword 设置管理员密码；已有密码时必须提供正确的旧密码。newPassword 为空表示关闭登录
func (s *Service) SetPassword(oldPassword, newPassword string) error {
	if hash := s.rawSetting(keyAdminPassword); hash != "" {
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPassword)) != nil {
			return errInvalid("旧密码不正确")
		}
	}
	if newPassword == "" {
		return s.setRawSetting(keyAdminPassword, "")
	}
	if len(newPassword) < 6 {
		return errInvalid("密码至少 6 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.setRawSetting(keyAdminPassword, string(hash))
}

// Login 校验密码，成功时返回会话令牌
func (s *Service) Login(password string) (string, error) {
	hash := s.rawSetting(keyAdminPassword)
	if hash == "" {
		return "", errInvalid("未设置管理员密码")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", errInvalid("密码不正确")
	}
	exp := time.Now().Add(SessionTTL).Unix()
	return strconv.FormatInt(exp, 10) + "." + s.sign(exp, hash), nil
}

// VerifySession 令牌格式：过期时间.HMAC(过期时间|密码哈希)。修改密码后旧令牌自动失效
func (s *Service) VerifySession(token string) bool {
	hash := s.rawSetting(keyAdminPassword)
	expStr, sig, ok := strings.Cut(token, ".")
	if hash == "" || !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(s.sign(exp, hash)))
}

func (s *Service) sign(exp int64, hash string) string {
	mac := hmac.New(sha256.New, s.sessionSecret())
	mac.Write([]byte(strconv.FormatInt(exp, 10) + "|" + hash))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) sessionSecret() []byte {
	if v := s.rawSetting(keySessionSecret); v != "" {
		if b, err := hex.DecodeString(v); err == nil {
			return b
		}
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	_ = s.setRawSetting(keySessionSecret, hex.EncodeToString(b))
	return b
}
