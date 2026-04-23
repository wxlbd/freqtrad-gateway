package data

import "testing"

func TestStartupBuffer_5m_200(t *testing.T) {
	t.Parallel()
	if got := ComputeStartupBuffer(200, []string{"5m"}); got != 240 {
		t.Fatalf("ComputeStartupBuffer(200,[5m]) = %d, want 240", got)
	}
}

func TestStartupBuffer_5m_201_CeilRounding(t *testing.T) {
	t.Parallel()
	if got := ComputeStartupBuffer(201, []string{"5m"}); got != 242 {
		t.Fatalf("ComputeStartupBuffer(201,[5m]) = %d, want 242", got)
	}
}

func TestStartupBuffer_MultiTF_UsesRatio(t *testing.T) {
	t.Parallel()
	if got := ComputeStartupBuffer(200, []string{"5m", "1h"}); got != 2880 {
		t.Fatalf("ComputeStartupBuffer(200,[5m,1h]) = %d, want 2880", got)
	}
}

func TestStartupBuffer_Empty_ReturnsSame(t *testing.T) {
	t.Parallel()
	if got := ComputeStartupBuffer(200, nil); got != 240 {
		t.Fatalf("ComputeStartupBuffer(200,nil) = %d, want 240", got)
	}
}
