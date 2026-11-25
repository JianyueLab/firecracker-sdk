package firecracker

import (
	"context"
	"net/http"
)

// SnapshotType controls whether to save all memory or only dirtied memory pages.
type SnapshotType string

// The supported snapshot formats.
const (
	SnapshotTypeFull SnapshotType = "Full"
	SnapshotTypeDiff SnapshotType = "Diff"
)

// SnapshotCreateParams selects the output files and snapshot format for a paused VM.
type SnapshotCreateParams struct {
	SnapshotPath      string       `json:"snapshot_path"`
	MemFilePath       string       `json:"mem_file_path"`
	SnapshotType      SnapshotType `json:"snapshot_type,omitempty"`
	SyncSnapshotFiles *bool        `json:"sync_snapshot_files,omitempty"`
}

// MemoryBackendType selects how Firecracker retrieves guest memory when restoring a snapshot.
type MemoryBackendType string

// The available snapshot memory backends.
const (
	MemoryBackendFile MemoryBackendType = "File"
	MemoryBackendUffd MemoryBackendType = "Uffd"
)

// MemoryBackend points to a guest memory file or an existing userfaultfd backend socket.
type MemoryBackend struct {
	BackendType MemoryBackendType `json:"backend_type"`
	BackendPath string            `json:"backend_path"`
}

// NetworkOverride replaces the host TAP device for an interface during restore.
type NetworkOverride struct {
	IfaceID     string `json:"iface_id"`
	HostDevName string `json:"host_dev_name"`
}

// VsockOverride replaces the virtio socket device's Unix socket path during restore.
type VsockOverride struct {
	UDSPath string `json:"uds_path"`
}

// SnapshotHugePages selects the memory mapping policy of a restored VM.
type SnapshotHugePages string

// Memory mapping policies supported during snapshot restore.
const (
	SnapshotHugePagesSnapshot    SnapshotHugePages = "Snapshot"
	SnapshotHugePagesNone        SnapshotHugePages = "None"
	SnapshotHugePagesTransparent SnapshotHugePages = "Transparent"
	SnapshotHugePages2M          SnapshotHugePages = "2M"
)

// SnapshotLoadParams configures restore into a fresh instance. Specify either MemBackend or MemFilePath,
// not both. Paths are interpreted by Firecracker, not by the SDK.
type SnapshotLoadParams struct {
	SnapshotPath        string            `json:"snapshot_path"`
	MemBackend          *MemoryBackend    `json:"mem_backend,omitempty"`
	MemFilePath         string            `json:"mem_file_path,omitempty"`         // Deprecated by Firecracker
	EnableDiffSnapshots bool              `json:"enable_diff_snapshots,omitempty"` // Deprecated by Firecracker
	TrackDirtyPages     bool              `json:"track_dirty_pages,omitempty"`
	ResumeVM            bool              `json:"resume_vm,omitempty"`
	NetworkOverrides    []NetworkOverride `json:"network_overrides,omitempty"`
	VsockOverride       *VsockOverride    `json:"vsock_override,omitempty"`
	ClockRealtime       bool              `json:"clock_realtime,omitempty"`
	HugePages           SnapshotHugePages `json:"huge_pages,omitempty"`
}

// CreateSnapshot asks Firecracker to save the currently paused VM to host files.
func (c *Client) CreateSnapshot(ctx context.Context, params SnapshotCreateParams) error {
	return c.write(ctx, http.MethodPut, "/snapshot/create", params)
}

// LoadSnapshot asks Firecracker to restore a VM from a snapshot.
func (c *Client) LoadSnapshot(ctx context.Context, params SnapshotLoadParams) error {
	return c.write(ctx, http.MethodPut, "/snapshot/load", params)
}
