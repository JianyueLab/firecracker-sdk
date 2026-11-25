package firecracker

import (
	"context"
	"fmt"
	"net/http"
	"unicode"
	"unicode/utf8"
)

// TokenBucket configures an operation or bandwidth budget. A zero size and refill time disable the bucket.
type TokenBucket struct {
	Size         uint64 `json:"size"`
	RefillTime   uint64 `json:"refill_time"` // Milliseconds
	OneTimeBurst uint64 `json:"one_time_burst,omitempty"`
}

// RateLimiter configures bandwidth and operation limits independently.
type RateLimiter struct {
	Bandwidth *TokenBucket `json:"bandwidth,omitempty"`
	Ops       *TokenBucket `json:"ops,omitempty"`
}

// DriveCacheType controls how a drive handles writes and flushes.
type DriveCacheType string

// The supported drive caching modes.
const (
	DriveCacheUnsafe    DriveCacheType = "Unsafe"
	DriveCacheWriteback DriveCacheType = "Writeback"
)

// DriveIOEngine selects the block I/O engine for a file-backed drive.
type DriveIOEngine string

// The supported block I/O engines.
const (
	DriveIOEngineSync  DriveIOEngine = "Sync"
	DriveIOEngineAsync DriveIOEngine = "Async"
)

// BlockTopology configures physical block layout and I/O hints.
type BlockTopology struct {
	PhysicalBlockExp uint8  `json:"physical_block_exp"`
	AlignmentOffset  uint8  `json:"alignment_offset"`
	MinIOSize        uint16 `json:"min_io_size"`
	OptIOSize        uint32 `json:"opt_io_size"`
}

// Drive configures a virtio block device backed by a host file or a vhost-user socket.
type Drive struct {
	DriveID      string         `json:"drive_id"`
	IsRootDevice bool           `json:"is_root_device"`
	PartUUID     string         `json:"partuuid,omitempty"`
	CacheType    DriveCacheType `json:"cache_type,omitempty"`
	IsReadOnly   *bool          `json:"is_read_only,omitempty"`
	Discard      *bool          `json:"discard,omitempty"`
	PathOnHost   string         `json:"path_on_host,omitempty"`
	RateLimiter  *RateLimiter   `json:"rate_limiter,omitempty"`
	IOEngine     DriveIOEngine  `json:"io_engine,omitempty"`
	BlkSize      *uint32        `json:"blk_size,omitempty"`
	Topology     *BlockTopology `json:"topology,omitempty"`
	Socket       string         `json:"socket,omitempty"`
	DMBSizeMiB   *uint64        `json:"dmb_size_mib,omitempty"`
}

// DrivePatch changes the backing path or rate limiter of a drive.
type DrivePatch struct {
	DriveID     string       `json:"drive_id"`
	PathOnHost  *string      `json:"path_on_host,omitempty"`
	RateLimiter *RateLimiter `json:"rate_limiter,omitempty"`
}

// Pmem configures a persistent memory device backed by a host file.
type Pmem struct {
	ID          string       `json:"id"`
	PathOnHost  string       `json:"path_on_host"`
	RootDevice  bool         `json:"root_device,omitempty"`
	ReadOnly    bool         `json:"read_only,omitempty"`
	RateLimiter *RateLimiter `json:"rate_limiter,omitempty"`
}

// PmemPatch changes the rate limiter of a persistent memory device.
type PmemPatch struct {
	ID          string       `json:"id"`
	RateLimiter *RateLimiter `json:"rate_limiter,omitempty"`
}

// NetworkInterface configures a guest NIC backed by a host TAP device.
type NetworkInterface struct {
	IfaceID       string       `json:"iface_id"`
	HostDevName   string       `json:"host_dev_name"`
	GuestMAC      string       `json:"guest_mac,omitempty"`
	MTU           *uint16      `json:"mtu,omitempty"`
	RXRateLimiter *RateLimiter `json:"rx_rate_limiter,omitempty"`
	TXRateLimiter *RateLimiter `json:"tx_rate_limiter,omitempty"`
	DMBSizeMiB    *uint64      `json:"dmb_size_mib,omitempty"`
}

// NetworkInterfacePatch changes only the supplied receive and transmit rate limiters.
type NetworkInterfacePatch struct {
	IfaceID       string       `json:"iface_id"`
	RXRateLimiter *RateLimiter `json:"rx_rate_limiter,omitempty"`
	TXRateLimiter *RateLimiter `json:"tx_rate_limiter,omitempty"`
}

// Vsock configures a virtio socket device. UDSPath is distinct from the Firecracker API socket.
type Vsock struct {
	GuestCID   uint32  `json:"guest_cid"`
	UDSPath    string  `json:"uds_path"`
	VsockID    string  `json:"vsock_id,omitempty"` // Deprecated by Firecracker
	DMBSizeMiB *uint64 `json:"dmb_size_mib,omitempty"`
}

// Entropy configures a virtio random number generator.
type Entropy struct {
	RateLimiter *RateLimiter `json:"rate_limiter,omitempty"`
}

// Serial configures the serial console output and its optional bandwidth limit.
type Serial struct {
	SerialOutPath string       `json:"serial_out_path,omitempty"`
	RateLimiter   *TokenBucket `json:"rate_limiter,omitempty"`
}

// PutDrive configures a block device using the same drive ID in the request path and body.
func (c *Client) PutDrive(ctx context.Context, drive Drive) error {
	return c.writeDevice(ctx, http.MethodPut, "/drives", drive.DriveID, drive)
}

// PatchDrive updates an existing drive.
func (c *Client) PatchDrive(ctx context.Context, patch DrivePatch) error {
	return c.writeDevice(ctx, http.MethodPatch, "/drives", patch.DriveID, patch)
}

// DeleteDrive hot-unplugs a drive. This Developer Preview operation requires PCI transport and
// the caller must release the device in the guest before invoking it.
func (c *Client) DeleteDrive(ctx context.Context, id string) error {
	return c.writeDevice(ctx, http.MethodDelete, "/drives", id, nil)
}

// PutPmem configures a persistent memory device.
func (c *Client) PutPmem(ctx context.Context, device Pmem) error {
	return c.writeDevice(ctx, http.MethodPut, "/pmem", device.ID, device)
}

// PatchPmem updates an existing persistent memory device.
func (c *Client) PatchPmem(ctx context.Context, patch PmemPatch) error {
	return c.writeDevice(ctx, http.MethodPatch, "/pmem", patch.ID, patch)
}

// DeletePmem hot-unplugs a persistent memory device. This Developer Preview operation requires
// PCI transport and the caller must release the device in the guest before invoking it.
func (c *Client) DeletePmem(ctx context.Context, id string) error {
	return c.writeDevice(ctx, http.MethodDelete, "/pmem", id, nil)
}

// PutNetworkInterface configures a guest NIC.
func (c *Client) PutNetworkInterface(ctx context.Context, device NetworkInterface) error {
	return c.writeDevice(ctx, http.MethodPut, "/network-interfaces", device.IfaceID, device)
}

// PatchNetworkInterface updates the rate limits on an existing guest NIC.
func (c *Client) PatchNetworkInterface(ctx context.Context, patch NetworkInterfacePatch) error {
	return c.writeDevice(ctx, http.MethodPatch, "/network-interfaces", patch.IfaceID, patch)
}

// DeleteNetworkInterface hot-unplugs a guest NIC. This Developer Preview operation requires
// PCI transport and the caller must release the device in the guest before invoking it.
func (c *Client) DeleteNetworkInterface(ctx context.Context, id string) error {
	return c.writeDevice(ctx, http.MethodDelete, "/network-interfaces", id, nil)
}

// PutVsock configures the guest's virtio socket device.
func (c *Client) PutVsock(ctx context.Context, device Vsock) error {
	return c.write(ctx, http.MethodPut, "/vsock", device)
}

// PutEntropy configures the guest's entropy device.
func (c *Client) PutEntropy(ctx context.Context, device Entropy) error {
	return c.write(ctx, http.MethodPut, "/entropy", device)
}

// PutSerial configures the serial console.
func (c *Client) PutSerial(ctx context.Context, device Serial) error {
	return c.write(ctx, http.MethodPut, "/serial", device)
}

func (c *Client) writeDevice(ctx context.Context, method, resource, id string, payload any) error {
	if id == "" || !utf8.ValidString(id) {
		return invalidDeviceID(method, resource, id)
	}
	for _, r := range id {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.Is(unicode.Other_Alphabetic, r) {
			return invalidDeviceID(method, resource, id)
		}
	}
	return c.write(ctx, method, resource+"/"+id, payload)
}

func invalidDeviceID(method, resource, id string) error {
	return fmt.Errorf(
		"firecracker: %s %s: invalid device ID %q: use letters, numbers, or underscores",
		method,
		resource,
		id,
	)
}
