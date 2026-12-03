package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.env")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadFile(t *testing.T) {
	p := writeFile(t, `# 注释
BERTHPORT_HOST=0.0.0.0
export BERTHPORT_PORT = 9100   # 行尾注释
FRONTEND_PORT="3100"
BERTHPORT_DATA_DIR=./mydata
BERTHPORT_ADMIN_PASSWORD='a #b'
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "0.0.0.0" || cfg.Port != 9100 || cfg.FrontendPort != 3100 || cfg.AdminPassword != "a #b" {
		t.Errorf("cfg = %+v", cfg)
	}
	if want := filepath.Join(filepath.Dir(p), "mydata"); cfg.DataDir != want {
		t.Errorf("data dir = %q, want %q", cfg.DataDir, want)
	}
	if cfg.File != p {
		t.Errorf("file = %q", cfg.File)
	}

	// 环境变量优先于配置文件
	t.Setenv("BERTHPORT_PORT", "9200")
	t.Setenv("BERTHPORT_DATA_DIR", "envdata")
	cfg, err = Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9200 || cfg.DataDir != "envdata" {
		t.Errorf("env should win: %+v", cfg)
	}
}

func TestLoadDefaultsAndErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8686 || cfg.FrontendPort != 0 || cfg.File != "" {
		t.Errorf("defaults = %+v", cfg)
	}

	// 当前目录下的默认配置文件
	if err := os.WriteFile(DefaultFile, []byte("BERTHPORT_PORT=9300\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(""); err != nil || cfg.Port != 9300 {
		t.Errorf("default file: %+v %v", cfg, err)
	}

	if _, err := Load(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Error("explicit missing file should fail")
	}
	if _, err := Load(writeFile(t, "OK=1\nnot a pair\n")); err == nil || !strings.Contains(err.Error(), ":2:") {
		t.Errorf("bad line error = %v", err)
	}
	if _, err := Load(writeFile(t, "BERTHPORT_PORT=70000\n")); err == nil {
		t.Error("invalid port should fail")
	}
	if _, err := Load(writeFile(t, "FRONTEND_PORT=abc\n")); err == nil {
		t.Error("invalid frontend port should fail")
	}
}

func TestSettingOverrides(t *testing.T) {
	cfg, err := Load(writeFile(t, "BERTHPORT_PORT_RANGE=20000-20099\nBERTHPORT_PORT_LISTEN_LAN=true\nBERTHPORT_PORT_REQUIRE_AUTH=false\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := cfg.SettingOverrides()
	if r, _ := o["port.range"].([]int); len(r) != 2 || r[0] != 20000 || r[1] != 20099 {
		t.Errorf("range = %v", o["port.range"])
	}
	if o["port.listen_lan"] != true || o["port.require_auth_on_lan"] != false {
		t.Errorf("overrides = %v", o)
	}

	// 未设置时不覆盖
	cfg, err = Load(writeFile(t, "BERTHPORT_PORT=9000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.SettingOverrides()) != 0 {
		t.Errorf("unexpected overrides: %v", cfg.SettingOverrides())
	}

	for _, bad := range []string{"BERTHPORT_PORT_RANGE=20099-20000", "BERTHPORT_PORT_RANGE=80-90", "BERTHPORT_PORT_RANGE=20000", "BERTHPORT_PORT_LISTEN_LAN=yes"} {
		if _, err := Load(writeFile(t, bad+"\n")); err == nil {
			t.Errorf("%s should fail", bad)
		}
	}
}
