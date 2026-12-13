package infra

import (
	"errors"
	"testing"

	"zweb-server/internal/config"
)

type fakeWriter struct {
	section string
	values  map[string]any
	err     error
}

func (f *fakeWriter) UpdateSection(section string, values map[string]any) error {
	f.section, f.values = section, values
	return f.err
}

func TestSaveMySQLKeepsPasswordAndWritesConfig(t *testing.T) {
	cfg := &config.Config{MySQL: config.MySQLConfig{
		Host: "old", Port: 3306, User: "u", Password: "secret", Database: "d",
	}}
	w := &fakeWriter{}
	svc := NewService(nil, nil, cfg, w, nil, nil)

	view, err := svc.SaveMySQL(MySQLInput{
		Host: " 10.0.0.5 ", Port: 3307, User: "root", Database: "zws",
	})
	if err != nil {
		t.Fatalf("SaveMySQL: %v", err)
	}
	if w.section != "mysql" {
		t.Fatalf("section = %q, want mysql", w.section)
	}
	if w.values["password"] != "secret" {
		t.Fatalf("password not preserved: %v", w.values["password"])
	}
	if view.Host != "10.0.0.5" || view.Port != 3307 {
		t.Fatalf("view = %+v", view)
	}
	if cfg.MySQL.Host != "10.0.0.5" || cfg.MySQL.Password != "secret" {
		t.Fatalf("in-memory cfg not updated: %+v", cfg.MySQL)
	}
	if !svc.DatabaseOverview().RestartRequired {
		t.Fatal("restartRequired should be true after save")
	}
}

func TestSaveMySQLValidation(t *testing.T) {
	svc := NewService(nil, nil, &config.Config{}, &fakeWriter{}, nil, nil)
	if _, err := svc.SaveMySQL(MySQLInput{Port: 3306}); !errors.Is(err, ErrMySQLFields) {
		t.Fatalf("err = %v, want ErrMySQLFields", err)
	}
	if _, err := svc.SaveRedis(RedisInput{Port: 6379}); !errors.Is(err, ErrRedisFields) {
		t.Fatalf("err = %v, want ErrRedisFields", err)
	}
}

func TestSaveRedisDefaultsAndPassword(t *testing.T) {
	cfg := &config.Config{Redis: config.RedisConfig{Host: "old", Port: 6379, Password: "rsecret"}}
	w := &fakeWriter{}
	svc := NewService(nil, nil, cfg, w, nil, nil)

	view, err := svc.SaveRedis(RedisInput{Host: " 127.0.0.1 ", Port: 6380})
	if err != nil {
		t.Fatalf("SaveRedis: %v", err)
	}
	if w.values["password"] != "rsecret" {
		t.Fatalf("password not preserved: %v", w.values["password"])
	}
	if _, ok := w.values["pool_size"]; ok {
		t.Fatalf("pool_size should not be written: %v", w.values)
	}
	if view.Host != "127.0.0.1" || view.Port != 6380 {
		t.Fatalf("view = %+v", view)
	}
}

func TestDatabaseOverviewRedisUnconfigured(t *testing.T) {
	svc := NewService(nil, nil, &config.Config{}, &fakeWriter{}, nil, nil)
	ov := svc.DatabaseOverview()
	if ov.Redis.Status.Error != "未配置" {
		t.Fatalf("redis status = %+v, want 未配置", ov.Redis.Status)
	}
	if ov.MySQL.Status.Error != "未初始化" {
		t.Fatalf("mysql status = %+v, want 未初始化", ov.MySQL.Status)
	}
}


func TestTCPAddress(t *testing.T) {
	cases := []struct {
		raw      string
		useSSL   bool
		expected string
	}{
		{"192.168.1.10:9000", false, "192.168.1.10:9000"},
		{"192.168.1.10:9000", true, "192.168.1.10:9000"},
		{"s3.example.com", true, "s3.example.com:443"},
		{"s3.example.com", false, "s3.example.com:80"},
		{"http://minio.local:9000/path", false, "minio.local:9000"},
		{"", false, ""},
	}
	for _, c := range cases {
		if got := tcpAddress(c.raw, c.useSSL, 80, 443); got != c.expected {
			t.Errorf("tcpAddress(%q, ssl=%v) = %q, want %q", c.raw, c.useSSL, got, c.expected)
		}
	}
}

func TestMQTTAddress(t *testing.T) {
	cases := []struct {
		raw      string
		expected string
	}{
		{"tcp://10.0.0.5:1883", "10.0.0.5:1883"},
		{"ssl://broker.example.com", "broker.example.com:8883"},
		{"mqtts://broker.example.com:9883", "broker.example.com:9883"},
		{"broker.example.com", "broker.example.com:1883"},
		{"tcp://broker/path", "broker:1883"},
		{"", ""},
	}
	for _, c := range cases {
		if got := mqttAddress(c.raw); got != c.expected {
			t.Errorf("mqttAddress(%q) = %q, want %q", c.raw, got, c.expected)
		}
	}
}
