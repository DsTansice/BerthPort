package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 应用启动配置。优先级：环境变量 > 配置文件 > 默认值
type Config struct {
	Host    string
	Port    int
	DataDir string
	DBType  string
	DBDSN   string
	// FrontendPort 开发时前端服务器的端口，未设置为 0；节点端口分配时避开
	FrontendPort  int
	AdminPassword string
	// 以下三项设置后，启动时覆盖页面上的对应设置（容器部署时与端口映射保持一致）
	PortRange       []int
	PortListenLAN   *bool
	PortRequireAuth *bool
	// File 实际加载的配置文件，未加载为空
	File string
}

const (
	DBSQLite   = "sqlite"
	DBPostgres = "postgres"
	DBMySQL    = "mysql"
)

// DefaultFile 默认配置文件名，依次在当前目录和可执行文件所在目录查找
const DefaultFile = ".env"

// Load 加载配置。path 为空时使用 BERTHPORT_CONFIG 或默认位置的配置文件（不存在则忽略）；
// 显式指定的文件不存在时报错
func Load(path string) (*Config, error) {
	file, values, err := loadFile(path)
	if err != nil {
		return nil, err
	}
	get := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		if v := values[key]; v != "" {
			return v
		}
		return def
	}

	cfg := &Config{
		Host:          get("BERTHPORT_HOST", "127.0.0.1"),
		DataDir:       get("BERTHPORT_DATA_DIR", "./data"),
		DBType:        get("BERTHPORT_DB_TYPE", DBSQLite),
		DBDSN:         get("BERTHPORT_DB_DSN", ""),
		AdminPassword: get("BERTHPORT_ADMIN_PASSWORD", ""),
		File:          file,
	}
	// 配置文件中的相对数据目录相对于配置文件所在目录
	if os.Getenv("BERTHPORT_DATA_DIR") == "" && values["BERTHPORT_DATA_DIR"] != "" && !filepath.IsAbs(cfg.DataDir) {
		cfg.DataDir = filepath.Join(filepath.Dir(file), cfg.DataDir)
	}

	if cfg.Port, err = parsePort("BERTHPORT_PORT", get("BERTHPORT_PORT", "8686")); err != nil {
		return nil, err
	}
	if v := get("FRONTEND_PORT", ""); v != "" {
		if cfg.FrontendPort, err = parsePort("FRONTEND_PORT", v); err != nil {
			return nil, err
		}
	}

	if v := get("BERTHPORT_PORT_RANGE", ""); v != "" {
		if cfg.PortRange, err = parseRange(v); err != nil {
			return nil, err
		}
	}
	if cfg.PortListenLAN, err = parseBool("BERTHPORT_PORT_LISTEN_LAN", get("BERTHPORT_PORT_LISTEN_LAN", "")); err != nil {
		return nil, err
	}
	if cfg.PortRequireAuth, err = parseBool("BERTHPORT_PORT_REQUIRE_AUTH", get("BERTHPORT_PORT_REQUIRE_AUTH", "")); err != nil {
		return nil, err
	}

	switch cfg.DBType {
	case DBSQLite:
		if cfg.DBDSN == "" {
			cfg.DBDSN = filepath.Join(cfg.DataDir, "berthport.db")
		}
	case DBPostgres, DBMySQL:
		if cfg.DBDSN == "" {
			return nil, fmt.Errorf("BERTHPORT_DB_DSN is required when BERTHPORT_DB_TYPE=%s", cfg.DBType)
		}
	default:
		return nil, fmt.Errorf("unsupported BERTHPORT_DB_TYPE: %q (sqlite/postgres/mysql)", cfg.DBType)
	}

	return cfg, nil
}

func parsePort(key, v string) (int, error) {
	port, err := strconv.Atoi(v)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid %s: %q", key, v)
	}
	return port, nil
}

// parseRange 解析 "20000-20099"
func parseRange(v string) ([]int, error) {
	a, b, ok := strings.Cut(v, "-")
	start, err1 := strconv.Atoi(strings.TrimSpace(a))
	end, err2 := strconv.Atoi(strings.TrimSpace(b))
	if !ok || err1 != nil || err2 != nil || start < 1024 || end > 65535 || start > end {
		return nil, fmt.Errorf("invalid BERTHPORT_PORT_RANGE: %q (expected e.g. 20000-20099, within 1024-65535)", v)
	}
	return []int{start, end}, nil
}

// parseBool 空值返回 nil（不覆盖）
func parseBool(key, v string) (*bool, error) {
	if v == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %q (true/false)", key, v)
	}
	return &b, nil
}

// SettingOverrides 需要在启动时写入的设置项（key 与 service 中的设置项一致）
func (c *Config) SettingOverrides() map[string]any {
	out := map[string]any{}
	if c.PortRange != nil {
		out["port.range"] = c.PortRange
	}
	if c.PortListenLAN != nil {
		out["port.listen_lan"] = *c.PortListenLAN
	}
	if c.PortRequireAuth != nil {
		out["port.require_auth_on_lan"] = *c.PortRequireAuth
	}
	return out
}

// loadFile 找到并解析配置文件，返回文件绝对路径和其中的键值
func loadFile(path string) (string, map[string]string, error) {
	explicit := path != ""
	if !explicit {
		path = os.Getenv("BERTHPORT_CONFIG")
		explicit = path != ""
	}
	candidates := []string{path}
	if !explicit {
		candidates = []string{DefaultFile}
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), DefaultFile))
		}
	}

	for _, p := range candidates {
		values, err := parseFile(p)
		if errors.Is(err, fs.ErrNotExist) && !explicit {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("config file: %w", err)
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", nil, err
		}
		return abs, values, nil
	}
	return "", map[string]string{}, nil
}

// parseFile 解析 KEY=VALUE 格式：# 开头为注释，值可用单引号或双引号包裹
func parseFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	values := map[string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("%s:%d: expected KEY=VALUE", path, n)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		} else if i := strings.Index(value, " #"); i >= 0 {
			// 未加引号的值支持行尾注释
			value = strings.TrimSpace(value[:i])
		}
		values[key] = value
	}
	return values, sc.Err()
}

// IsLocalOnly 管理后台是否只监听本机
func (c *Config) IsLocalOnly() bool {
	return c.Host == "127.0.0.1" || c.Host == "localhost" || c.Host == "::1"
}

func (c *Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
