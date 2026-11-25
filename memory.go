package firecracker

import (
	"context"
	"net/http"
)

// Balloon configures a virtio balloon and optional guest statistics and free-page features.
type Balloon struct {
	AmountMiB            uint32 `json:"amount_mib"`
	DeflateOnOOM         bool   `json:"deflate_on_oom"`
	StatsPollingInterval uint16 `json:"stats_polling_interval_s,omitempty"` // Seconds
	FreePageHinting      bool   `json:"free_page_hinting,omitempty"`
	FreePageReporting    bool   `json:"free_page_reporting,omitempty"`
}

// BalloonPatch sets the target size of an existing balloon.
type BalloonPatch struct {
	AmountMiB uint32 `json:"amount_mib"`
}

// BalloonStatsPatch sets the statistics polling interval in seconds. Zero disables polling.
type BalloonStatsPatch struct {
	StatsPollingInterval uint16 `json:"stats_polling_interval_s"`
}

// BalloonStats contains balloon statistics. Optional guest counters are nil when not reported.
type BalloonStats struct {
	TargetPages        uint32  `json:"target_pages"`
	ActualPages        uint32  `json:"actual_pages"`
	TargetMiB          uint32  `json:"target_mib"`
	ActualMiB          uint32  `json:"actual_mib"`
	SwapIn             *uint64 `json:"swap_in,omitempty"`
	SwapOut            *uint64 `json:"swap_out,omitempty"`
	MajorFaults        *uint64 `json:"major_faults,omitempty"`
	MinorFaults        *uint64 `json:"minor_faults,omitempty"`
	FreeMemory         *uint64 `json:"free_memory,omitempty"`
	TotalMemory        *uint64 `json:"total_memory,omitempty"`
	AvailableMemory    *uint64 `json:"available_memory,omitempty"`
	DiskCaches         *uint64 `json:"disk_caches,omitempty"`
	HugetlbAllocations *uint64 `json:"hugetlb_allocations,omitempty"`
	HugetlbFailures    *uint64 `json:"hugetlb_failures,omitempty"`
	OOMKill            *uint64 `json:"oom_kill,omitempty"`
	AllocStall         *uint64 `json:"alloc_stall,omitempty"`
	AsyncScan          *uint64 `json:"async_scan,omitempty"`
	DirectScan         *uint64 `json:"direct_scan,omitempty"`
	AsyncReclaim       *uint64 `json:"async_reclaim,omitempty"`
	DirectReclaim      *uint64 `json:"direct_reclaim,omitempty"`
}

// BalloonHintingStart controls how the guest acknowledges a stop command.
type BalloonHintingStart struct {
	AcknowledgeOnStop *bool `json:"acknowledge_on_stop,omitempty"`
}

// BalloonHintingStatus reports the last host and guest hinting commands.
type BalloonHintingStatus struct {
	HostCmd  uint32  `json:"host_cmd"`
	GuestCmd *uint32 `json:"guest_cmd,omitempty"`
}

// MemoryHotplugConfig defines the hotpluggable memory region and its granularity.
type MemoryHotplugConfig struct {
	TotalSizeMiB uint32  `json:"total_size_mib"`
	SlotSizeMiB  *uint32 `json:"slot_size_mib,omitempty"`
	BlockSizeMiB *uint32 `json:"block_size_mib,omitempty"`
}

// MemoryHotplugPatch requests a new size for hotpluggable memory.
type MemoryHotplugPatch struct {
	RequestedSizeMiB uint32 `json:"requested_size_mib"`
}

// MemoryHotplugStatus reports the configuration and actual and requested hotpluggable memory sizes.
type MemoryHotplugStatus struct {
	TotalSizeMiB     uint32 `json:"total_size_mib"`
	SlotSizeMiB      uint32 `json:"slot_size_mib"`
	BlockSizeMiB     uint32 `json:"block_size_mib"`
	PluggedSizeMiB   uint32 `json:"plugged_size_mib"`
	RequestedSizeMiB uint32 `json:"requested_size_mib"`
}

// GetBalloon reads the current balloon configuration.
func (c *Client) GetBalloon(ctx context.Context) (Balloon, error) {
	return get[Balloon](ctx, c, "/balloon")
}

// PutBalloon configures a virtio balloon before boot.
func (c *Client) PutBalloon(ctx context.Context, config Balloon) error {
	return c.write(ctx, http.MethodPut, "/balloon", config)
}

// PatchBalloon updates the balloon target size.
func (c *Client) PatchBalloon(ctx context.Context, patch BalloonPatch) error {
	return c.write(ctx, http.MethodPatch, "/balloon", patch)
}

// GetBalloonStats reads the most recent available balloon statistics.
func (c *Client) GetBalloonStats(ctx context.Context) (BalloonStats, error) {
	return get[BalloonStats](ctx, c, "/balloon/statistics")
}

// PatchBalloonStats updates the balloon statistics polling interval.
func (c *Client) PatchBalloonStats(ctx context.Context, patch BalloonStatsPatch) error {
	return c.write(ctx, http.MethodPatch, "/balloon/statistics", patch)
}

// StartBalloonHinting starts free-page hinting. The zero value of config uses Firecracker's defaults.
func (c *Client) StartBalloonHinting(ctx context.Context, config BalloonHintingStart) error {
	return c.write(ctx, http.MethodPatch, "/balloon/hinting/start", config)
}

// GetBalloonHintingStatus reads the free-page hinting status.
func (c *Client) GetBalloonHintingStatus(ctx context.Context) (BalloonHintingStatus, error) {
	return get[BalloonHintingStatus](ctx, c, "/balloon/hinting/status")
}

// StopBalloonHinting requests that the guest stop free-page hinting.
func (c *Client) StopBalloonHinting(ctx context.Context) error {
	return c.write(ctx, http.MethodPatch, "/balloon/hinting/stop", nil)
}

// GetMemoryHotplug reads the memory hotplug device status.
func (c *Client) GetMemoryHotplug(ctx context.Context) (MemoryHotplugStatus, error) {
	return get[MemoryHotplugStatus](ctx, c, "/hotplug/memory")
}

// PutMemoryHotplug configures the memory hotplug device before boot.
func (c *Client) PutMemoryHotplug(ctx context.Context, config MemoryHotplugConfig) error {
	return c.write(ctx, http.MethodPut, "/hotplug/memory", config)
}

// PatchMemoryHotplug requests a change to the hotpluggable memory size.
func (c *Client) PatchMemoryHotplug(ctx context.Context, patch MemoryHotplugPatch) error {
	return c.write(ctx, http.MethodPatch, "/hotplug/memory", patch)
}
