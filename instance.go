package firecracker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// InstanceState is the current Firecracker instance state reported by DescribeInstance.
type InstanceState string

// Instance states returned by Firecracker.
const (
	InstanceStateNotStarted InstanceState = "Not started"
	InstanceStateRunning    InstanceState = "Running"
	InstanceStatePaused     InstanceState = "Paused"
)

// InstanceInfo describes the VM instance and its current state.
type InstanceInfo struct {
	AppName    string        `json:"app_name"`
	ID         string        `json:"id"`
	State      InstanceState `json:"state"`
	VMMVersion string        `json:"vmm_version"`
}

// Version contains the Firecracker build version returned by GetVersion.
type Version struct {
	FirecrackerVersion string `json:"firecracker_version"`
}

// Action identifies a synchronous Firecracker action.
type Action string

// The synchronous actions supported by Firecracker.
const (
	ActionInstanceStart  Action = "InstanceStart"
	ActionFlushMetrics   Action = "FlushMetrics"
	ActionSendCtrlAltDel Action = "SendCtrlAltDel"
)

// VMState is the requested state transition, not the state reported by DescribeInstance.
type VMState string

// The supported pause and resume transitions.
const (
	VMStatePaused  VMState = "Paused"
	VMStateResumed VMState = "Resumed"
)

// VMConfig is the configuration exported by Firecracker. It is not a complete record of the requests used
// to configure a VM. Firecracker may omit or return null for individual devices and settings.
type VMConfig struct {
	Balloon           *Balloon             `json:"balloon,omitempty"`
	Drives            []Drive              `json:"drives"`
	BootSource        *BootSource          `json:"boot-source,omitempty"`
	CPUConfig         *CPUConfig           `json:"cpu-config,omitempty"`
	Enclave           *EnclaveConfig       `json:"enclave,omitempty"`
	Logger            *Logger              `json:"logger,omitempty"`
	MachineConfig     *MachineConfig       `json:"machine-config,omitempty"`
	Metrics           *Metrics             `json:"metrics,omitempty"`
	MemoryHotplug     *MemoryHotplugConfig `json:"memory-hotplug,omitempty"`
	MMDSConfig        *MMDSConfig          `json:"mmds-config,omitempty"`
	NetworkInterfaces []NetworkInterface   `json:"network-interfaces"`
	Pmem              []Pmem               `json:"pmem"`
	Vsock             *Vsock               `json:"vsock,omitempty"`
	Entropy           *Entropy             `json:"entropy,omitempty"`
}

// DescribeInstance reads the instance ID, state, and VMM version.
func (c *Client) DescribeInstance(ctx context.Context) (InstanceInfo, error) {
	info, err := get[InstanceInfo](ctx, c, "/")
	if err != nil {
		return InstanceInfo{}, err
	}
	fields := [...]struct{ name, value string }{
		{"app_name", info.AppName},
		{"id", info.ID},
		{"state", string(info.State)},
		{"vmm_version", info.VMMVersion},
	}
	for _, field := range fields {
		if strings.TrimSpace(field.value) == "" {
			return InstanceInfo{}, fmt.Errorf("firecracker: GET /: invalid response: missing or empty %s", field.name)
		}
	}
	return info, nil
}

// GetVersion reads the Firecracker build version.
func (c *Client) GetVersion(ctx context.Context) (Version, error) {
	version, err := get[Version](ctx, c, "/version")
	if err != nil {
		return Version{}, err
	}
	if strings.TrimSpace(version.FirecrackerVersion) == "" {
		return Version{}, errors.New(
			"firecracker: GET /version: invalid response: missing or empty firecracker_version",
		)
	}
	return version, nil
}

// GetVMConfig reads the configuration that Firecracker can export for this VM.
func (c *Client) GetVMConfig(ctx context.Context) (VMConfig, error) {
	return get[VMConfig](ctx, c, "/vm/config")
}

// RunAction invokes one synchronous Firecracker action.
func (c *Client) RunAction(ctx context.Context, action Action) error {
	payload := struct {
		Action Action `json:"action_type"`
	}{Action: action}
	return c.write(ctx, http.MethodPut, "/actions", payload)
}

// SetVMState requests a pause or resume transition.
func (c *Client) SetVMState(ctx context.Context, state VMState) error {
	payload := struct {
		State VMState `json:"state"`
	}{State: state}
	return c.write(ctx, http.MethodPatch, "/vm", payload)
}

// Start boots an already configured VM. It does not start the Firecracker process.
func (c *Client) Start(ctx context.Context) error {
	return c.RunAction(ctx, ActionInstanceStart)
}

// Pause pauses the VM.
func (c *Client) Pause(ctx context.Context) error {
	return c.SetVMState(ctx, VMStatePaused)
}

// Resume resumes a paused VM.
func (c *Client) Resume(ctx context.Context) error {
	return c.SetVMState(ctx, VMStateResumed)
}

// FlushMetrics requests an immediate write to the configured metrics output.
func (c *Client) FlushMetrics(ctx context.Context) error {
	return c.RunAction(ctx, ActionFlushMetrics)
}

// SendCtrlAltDel sends the Ctrl-Alt-Del action to the guest on supported hosts.
func (c *Client) SendCtrlAltDel(ctx context.Context) error {
	return c.RunAction(ctx, ActionSendCtrlAltDel)
}
