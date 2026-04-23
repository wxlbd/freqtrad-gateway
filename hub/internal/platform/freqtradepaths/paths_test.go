package freqtradepaths

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestResolveDataDirRef_RejectsTraversal(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{"../daily", "nested/../../daily", "nested/../.."} {
		if _, err := ResolveDataDirRef(ref); err == nil {
			t.Fatalf("ResolveDataDirRef(%q) error = nil, want non-nil", ref)
		}
	}
}

func TestResolveDataDirRef_ReturnsUserDataPath(t *testing.T) {
	t.Parallel()

	got, err := ResolveDataDirRef("binance/spot")
	if err != nil {
		t.Fatalf("ResolveDataDirRef() error = %v", err)
	}
	if want := UserDir + "/data/binance/spot"; got != want {
		t.Fatalf("ResolveDataDirRef() = %q, want %q", got, want)
	}
}

func TestStrategyTaskDir(t *testing.T) {
	t.Parallel()

	taskID := uuid.Must(uuid.NewRandom())
	got := StrategyTaskDir(taskID)
	if !strings.HasSuffix(got, "/strategies/"+taskID.String()) {
		t.Fatalf("StrategyTaskDir() = %q, want suffix %q", got, "/strategies/"+taskID.String())
	}
	if !strings.HasPrefix(got, UserDir+"/") {
		t.Fatalf("StrategyTaskDir() = %q, want prefix %q", got, UserDir+"/")
	}
}
