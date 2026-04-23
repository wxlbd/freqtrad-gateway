//go:build integration

package objectstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestPutGet_RoundTrip(t *testing.T) {
	client := newTestClient(t)
	ctx := context.Background()
	payload := []byte("hello object store")

	if err := client.Put(
		ctx,
		"artifacts/report.txt",
		bytes.NewReader(payload),
		int64(len(payload)),
		"text/plain",
	); err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	reader, err := client.Get(ctx, "artifacts/report.txt")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}()

	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("Get() bytes = %q, want %q", got, payload)
	}
}

func TestExists_TrueAfterPut_FalseForMissing(t *testing.T) {
	client := newTestClient(t)
	ctx := context.Background()

	exists, err := client.Exists(ctx, "missing.txt")
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if exists {
		t.Fatal("Exists() = true, want false for missing object")
	}

	payload := []byte("present")
	if err := client.Put(
		ctx,
		"artifacts/present.txt",
		bytes.NewReader(payload),
		int64(len(payload)),
		"text/plain",
	); err != nil {
		t.Fatalf("Put() error = %v", err)
	}

	exists, err = client.Exists(ctx, "artifacts/present.txt")
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if !exists {
		t.Fatal("Exists() = false, want true after Put")
	}
}

func newTestClient(t *testing.T) Client {
	t.Helper()

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
		ExposedPorts: []string{"9000/tcp"},
		Env: map[string]string{
			"MINIO_ROOT_USER":     "hubadmin",
			"MINIO_ROOT_PASSWORD": "hubadminpw",
		},
		Cmd:        []string{"server", "/data"},
		WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(30 * time.Second),
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("GenericContainer() error = %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Fatalf("Terminate() error = %v", err)
		}
	})

	endpoint, err := minioEndpoint(ctx, container)
	if err != nil {
		t.Fatalf("minioEndpoint() error = %v", err)
	}

	client, err := New(Config{
		Endpoint:  endpoint,
		AccessKey: "hubadmin",
		SecretKey: "hubadminpw",
		Bucket:    "hub-artifacts",
		UseSSL:    false,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return client
}

func minioEndpoint(ctx context.Context, container testcontainers.Container) (string, error) {
	host, err := container.Host(ctx)
	if err != nil {
		return "", err
	}

	port, err := container.MappedPort(ctx, "9000/tcp")
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s:%s", normalizeHost(host), port.Port()), nil
}

func normalizeHost(host string) string {
	if host == "" {
		return "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		return fmt.Sprintf("[%s]", host)
	}
	return host
}
