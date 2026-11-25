package firecracker

import (
	"context"
	"net/http"
)

// BootSource selects a guest kernel and optional initrd in Firecracker's filesystem.
type BootSource struct {
	KernelImagePath string  `json:"kernel_image_path"`
	BootArgs        *string `json:"boot_args,omitempty"`
	InitrdPath      string  `json:"initrd_path,omitempty"`
}

// CPUTemplate is a deprecated static CPU template name. Availability depends on the host architecture.
type CPUTemplate string

// Static CPU template names recognized by Firecracker.
const (
	CPUTemplateNone CPUTemplate = "None"
	CPUTemplateC3   CPUTemplate = "C3"
	CPUTemplateT2   CPUTemplate = "T2"
	CPUTemplateT2S  CPUTemplate = "T2S"
	CPUTemplateT2CL CPUTemplate = "T2CL"
	CPUTemplateT2A  CPUTemplate = "T2A"
	CPUTemplateV1N1 CPUTemplate = "V1N1"
)

// HugePages selects how Firecracker maps guest memory.
type HugePages string

// Memory mapping policies supported by machine configuration.
const (
	HugePagesNone        HugePages = "None"
	HugePagesTransparent HugePages = "Transparent"
	HugePages2M          HugePages = "2M"
)

// MachineConfig describes the guest CPU and memory configuration.
type MachineConfig struct {
	VCPUCount       uint16      `json:"vcpu_count"`
	MemSizeMiB      uint64      `json:"mem_size_mib"`
	SMT             bool        `json:"smt,omitempty"`
	TrackDirtyPages bool        `json:"track_dirty_pages,omitempty"`
	CPUTemplate     CPUTemplate `json:"cpu_template,omitempty"`
	HugePages       HugePages   `json:"huge_pages,omitempty"`
	GDBSocketPath   string      `json:"gdb_socket_path,omitempty"` // Requires a gdb-enabled Firecracker build
}

// MachineConfigPatch updates only the supplied fields. A non-nil pointer can explicitly set a zero value.
type MachineConfigPatch struct {
	VCPUCount       *uint16      `json:"vcpu_count,omitempty"`
	MemSizeMiB      *uint64      `json:"mem_size_mib,omitempty"`
	SMT             *bool        `json:"smt,omitempty"`
	TrackDirtyPages *bool        `json:"track_dirty_pages,omitempty"`
	CPUTemplate     *CPUTemplate `json:"cpu_template,omitempty"`
	HugePages       *HugePages   `json:"huge_pages,omitempty"`
	GDBSocketPath   *string      `json:"gdb_socket_path,omitempty"` // Requires a gdb-enabled Firecracker build
}

// CPUConfig is a custom CPU template. Use only the modifiers supported by the host architecture.
type CPUConfig struct {
	KVMCapabilities []string              `json:"kvm_capabilities,omitempty"`
	CPUIDModifiers  []CPUIDLeafModifier   `json:"cpuid_modifiers,omitempty"`
	MSRModifiers    []MSRModifier         `json:"msr_modifiers,omitempty"`
	RegModifiers    []ARMRegisterModifier `json:"reg_modifiers,omitempty"`
	VCPUFeatures    []VCPUFeature         `json:"vcpu_features,omitempty"`
}

// CPUIDLeafModifier configures a CPUID leaf and its register overrides on x86_64.
type CPUIDLeafModifier struct {
	Leaf      string                  `json:"leaf"`
	Subleaf   string                  `json:"subleaf"`
	Flags     uint32                  `json:"flags"`
	Modifiers []CPUIDRegisterModifier `json:"modifiers"`
}

// CPUIDRegister is an x86_64 CPUID output register.
type CPUIDRegister string

// The four x86_64 CPUID output registers.
const (
	CPUIDRegisterEAX CPUIDRegister = "eax"
	CPUIDRegisterEBX CPUIDRegister = "ebx"
	CPUIDRegisterECX CPUIDRegister = "ecx"
	CPUIDRegisterEDX CPUIDRegister = "edx"
)

// CPUIDRegisterModifier applies a Firecracker bitmap to a CPUID output register.
type CPUIDRegisterModifier struct {
	Register CPUIDRegister `json:"register"`
	Bitmap   string        `json:"bitmap"`
}

// MSRModifier applies a Firecracker bitmap to an x86_64 model-specific register.
type MSRModifier struct {
	Addr   string `json:"addr"`
	Bitmap string `json:"bitmap"`
}

// ARMRegisterModifier applies a Firecracker bitmap to an aarch64 register.
type ARMRegisterModifier struct {
	Addr   string `json:"addr"`
	Bitmap string `json:"bitmap"`
}

// VCPUFeature applies a Firecracker bitmap to an aarch64 vCPU feature.
type VCPUFeature struct {
	Index  uint32 `json:"index"`
	Bitmap string `json:"bitmap"`
}

// LogLevel sets the minimum verbosity of Firecracker logs.
type LogLevel string

// Log levels accepted by Firecracker.
const (
	LogLevelOff   LogLevel = "Off"
	LogLevelError LogLevel = "Error"
	LogLevelWarn  LogLevel = "Warn"
	LogLevelInfo  LogLevel = "Info"
	LogLevelDebug LogLevel = "Debug"
	LogLevelTrace LogLevel = "Trace"
)

// Logger configures the destination and format of Firecracker logs.
// A nil Module preserves the current filter; a pointer to an empty string disables prefix filtering.
type Logger struct {
	Level         LogLevel `json:"level,omitempty"`
	LogPath       string   `json:"log_path,omitempty"`
	ShowLevel     *bool    `json:"show_level,omitempty"`
	ShowLogOrigin *bool    `json:"show_log_origin,omitempty"`
	Module        *string  `json:"module,omitempty"`
}

// Metrics configures Firecracker's JSON metrics output.
type Metrics struct {
	MetricsPath string            `json:"metrics_path"`
	EmitID      bool              `json:"emit_id,omitempty"`
	Properties  map[string]string `json:"properties,omitempty"`
}

// EnclaveConfig configures the Nitro Enclaves backend on supported hosts.
type EnclaveConfig struct {
	CPUIDs        []uint32          `json:"cpu_ids,omitempty"`
	DebugMode     bool              `json:"debug_mode,omitempty"`
	DirectMode    bool              `json:"direct_mode,omitempty"`
	CPUOvercommit bool              `json:"cpu_overcommit,omitempty"`
	CPUAccounting bool              `json:"cpu_accounting,omitempty"`
	HotplugMode   bool              `json:"hotplug_mode,omitempty"`
	NUMANodes     []EnclaveNUMANode `json:"numa_nodes,omitempty"`
}

// EnclaveNUMANode assigns vCPUs and memory to a guest NUMA node using resources from a host node.
type EnclaveNUMANode struct {
	ParentNUMA uint16 `json:"parent_numa"`
	VCPUCount  uint16 `json:"vcpu_count"`
	MemSizeMiB uint64 `json:"mem_size_mib"`
}

// PutBootSource configures the guest kernel before boot.
func (c *Client) PutBootSource(ctx context.Context, source BootSource) error {
	return c.write(ctx, http.MethodPut, "/boot-source", source)
}

// PutCPUConfig installs a custom CPU template before boot.
func (c *Client) PutCPUConfig(ctx context.Context, config CPUConfig) error {
	return c.write(ctx, http.MethodPut, "/cpu-config", config)
}

// GetMachineConfig reads the current CPU and memory configuration.
func (c *Client) GetMachineConfig(ctx context.Context) (MachineConfig, error) {
	return get[MachineConfig](ctx, c, "/machine-config")
}

// PutMachineConfig replaces the machine configuration before boot.
func (c *Client) PutMachineConfig(ctx context.Context, config MachineConfig) error {
	return c.write(ctx, http.MethodPut, "/machine-config", config)
}

// PatchMachineConfig updates only the supplied machine settings before boot.
func (c *Client) PatchMachineConfig(ctx context.Context, patch MachineConfigPatch) error {
	return c.write(ctx, http.MethodPatch, "/machine-config", patch)
}

// PutLogger configures Firecracker logging.
func (c *Client) PutLogger(ctx context.Context, config Logger) error {
	return c.write(ctx, http.MethodPut, "/logger", config)
}

// PutMetrics configures Firecracker metrics output.
func (c *Client) PutMetrics(ctx context.Context, config Metrics) error {
	return c.write(ctx, http.MethodPut, "/metrics", config)
}

// GetEnclaveConfig reads the Nitro Enclaves configuration.
func (c *Client) GetEnclaveConfig(ctx context.Context) (EnclaveConfig, error) {
	return get[EnclaveConfig](ctx, c, "/enclave")
}

// PutEnclaveConfig configures a Nitro Enclaves instance before boot.
func (c *Client) PutEnclaveConfig(ctx context.Context, config EnclaveConfig) error {
	return c.write(ctx, http.MethodPut, "/enclave", config)
}
