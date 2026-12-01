package config

import (
	"testing"
)

func TestEnvironmentOverrides(t *testing.T) {
	t.Setenv("BASE_SECURITY_SECRET", "01234567890123456789012345678901")
	t.Setenv("BASE_SERVER_ADDR", ":9999")
	cfg, err := Load("../../../configs/test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Addr != ":9999" {
		t.Fatal("environment override ignored")
	}
	t.Setenv("BASE_SECURITY_MODE", "redis")
	if _, err := Load("../../../configs/test.yaml"); err == nil {
		t.Fatal("redis mode accepted without redis")
	}
}
