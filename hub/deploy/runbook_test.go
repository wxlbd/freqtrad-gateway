package deploy_test

import (
	"os"
	"strings"
	"testing"
)

func TestRunbook_RequiredSectionsExist(t *testing.T) {
	body := readRunbook(t)
	required := []string{
		"## 启动",
		"## 迁移",
		"## 本地运行",
		"## 排障",
	}

	for _, section := range required {
		if !strings.Contains(body, section) {
			t.Fatalf("runbook missing required section %q", section)
		}
	}
}

func TestRunbook_ContainsStartupCommands(t *testing.T) {
	body := readRunbook(t)
	required := []string{
		"docker compose -f hub/deploy/docker-compose.dev.yml up -d",
		"make -C hub run-hub",
	}

	for _, command := range required {
		if !strings.Contains(body, command) {
			t.Fatalf("runbook missing required command %q", command)
		}
	}
}

func TestRunbook_TroubleshootingTopicsExist(t *testing.T) {
	body := readRunbook(t)
	required := []string{
		"Gateway owner 锁",
		"WS 重连",
		"回测 worker 租约过期",
		"S3 访问权限",
	}

	for _, topic := range required {
		if !strings.Contains(body, topic) {
			t.Fatalf("runbook missing troubleshooting topic %q", topic)
		}
	}
}

func readRunbook(t *testing.T) string {
	t.Helper()

	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	return string(body)
}
