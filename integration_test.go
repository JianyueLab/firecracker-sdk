//go:build linux && integration

package firecracker_test

import (
	"os"
	"testing"
)

func TestFirecrackerIntegration(t *testing.T) {
	t.Parallel()
	path := os.Getenv("FIRECRACKER_SOCKET")
	if path == "" {
		t.Fatal("set FIRECRACKER_SOCKET to the API socket of a Firecracker v1.18.0 instance")
	}
	client := newTestClient(t, path)
	version, err := client.GetVersion(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if version.FirecrackerVersion != "1.18.0" {
		t.Fatalf("expected Firecracker 1.18.0, got %q", version.FirecrackerVersion)
	}
	info, err := client.DescribeInstance(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.ID == "" || info.State == "" || info.VMMVersion != version.FirecrackerVersion {
		t.Errorf("unexpected instance info: %+v", info)
	}
	machine, err := client.GetMachineConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if machine.VCPUCount == 0 || machine.MemSizeMiB == 0 {
		t.Errorf("unexpected machine configuration: %+v", machine)
	}
}
