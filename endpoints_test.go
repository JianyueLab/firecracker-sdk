package firecracker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JianyueLab/firecracker-sdk"
)

type endpointCase struct {
	name     string
	method   string
	path     string
	body     string
	response string
	call     func(context.Context, *firecracker.Client) (any, error)
	want     any
}

type connectionIDKey struct{}

func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "fc-sdk-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func startUnixServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	path := filepath.Join(shortTempDir(t), "api.sock")
	startUnixServerAt(t, path, handler)
	return path
}

func startUnixServerAt(t *testing.T, path string, handler http.HandlerFunc) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var connectionIDs atomic.Uint64
	server := &httptest.Server{
		Listener: listener,
		Config: &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
			ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
				return context.WithValue(ctx, connectionIDKey{}, connectionIDs.Add(1))
			},
		},
	}
	server.Start()
	t.Cleanup(server.Close)
}

func newTestClient(t *testing.T, path string, opts ...firecracker.Option) *firecracker.Client {
	t.Helper()
	client, err := firecracker.NewClient(path, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func ptr[T any](value T) *T { return &value }

func readCase[T any](
	name, path, response string, call func(*firecracker.Client, context.Context) (T, error), want T,
) endpointCase {
	return endpointCase{
		name: name, method: http.MethodGet, path: path, response: response, want: want,
		call: func(ctx context.Context, c *firecracker.Client) (any, error) { return call(c, ctx) },
	}
}

func writeCase[T any](
	name, method, path, body string, call func(*firecracker.Client, context.Context, T) error, arg T,
) endpointCase {
	return bodylessCase(name, method, path, func(c *firecracker.Client, ctx context.Context) error {
		return call(c, ctx, arg)
	}).withBody(body)
}

func bodylessCase(
	name, method, path string, call func(*firecracker.Client, context.Context) error,
) endpointCase {
	return endpointCase{
		name: name, method: method, path: path,
		call: func(ctx context.Context, c *firecracker.Client) (any, error) { return nil, call(c, ctx) },
	}
}

func (tc endpointCase) withBody(body string) endpointCase {
	tc.body = body
	return tc
}

func checkRequest(t *testing.T, req *http.Request, tc endpointCase) {
	t.Helper()
	if req.Method != tc.method || req.RequestURI != tc.path {
		t.Errorf("request = %s %s, want %s %s", req.Method, req.RequestURI, tc.method, tc.path)
	}
	if req.Proto != "HTTP/1.1" || req.Host != "localhost" || req.Header.Get("Accept") != "application/json" {
		t.Errorf("unexpected HTTP framing: %s, host %q, headers %v", req.Proto, req.Host, req.Header)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Error(err)
		return
	}
	if tc.body == "" {
		if len(body) != 0 || req.Header.Get("Content-Type") != "" {
			t.Errorf("expected no body, got %q with headers %v", body, req.Header)
		}
		return
	}
	if req.Header.Get("Content-Type") != "application/json" || req.ContentLength != int64(len(body)) {
		t.Errorf("unexpected JSON framing: content length %d, headers %v", req.ContentLength, req.Header)
	}
	got, err := decodeTestObject(bytes.NewReader(body))
	if err != nil {
		t.Errorf("invalid request JSON: %v", err)
		return
	}
	want, err := decodeTestObject(strings.NewReader(tc.body))
	if err != nil {
		t.Errorf("invalid test fixture: %v", err)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request body = %s, want %s", body, tc.body)
	}
}

func decodeTestObject(reader io.Reader) (map[string]any, error) {
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var document map[string]any
	err := decoder.Decode(&document)
	return document, err
}

func runEndpointCase(t *testing.T, tc endpointCase) {
	t.Helper()
	path := startUnixServer(t, func(w http.ResponseWriter, req *http.Request) {
		checkRequest(t, req, tc)
		if tc.response == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, tc.response); err != nil {
			t.Error(err)
		}
	})
	got, err := tc.call(t.Context(), newTestClient(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, tc.want) {
		t.Errorf("result = %#v, want %#v", got, tc.want)
	}
}

func TestEndpoints(t *testing.T) {
	t.Parallel()
	cases := append(instanceCases(), configurationCases()...)
	cases = append(cases, deviceCases()...)
	cases = append(cases, memoryCases()...)
	cases = append(cases, metadataAndSnapshotCases()...)
	if len(cases) != 43 {
		t.Fatalf("expected 43 stable-version operations, got %d", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runEndpointCase(t, tc)
		})
	}
}

func instanceCases() []endpointCase {
	return []endpointCase{
		readCase(
			"DescribeInstance",
			"/",
			`{"app_name":"Firecracker","id":"demo","state":"Not started","vmm_version":"1.18.0"}`,
			(*firecracker.Client).DescribeInstance,
			firecracker.InstanceInfo{
				AppName: "Firecracker", ID: "demo", State: firecracker.InstanceStateNotStarted, VMMVersion: "1.18.0",
			},
		),
		readCase("GetVersion", "/version", `{"firecracker_version":"1.18.0","future_field":42}`,
			(*firecracker.Client).GetVersion, firecracker.Version{FirecrackerVersion: "1.18.0"}),
		readCase("GetVMConfig", "/vm/config", `{"boot-source":{"kernel_image_path":"/vmlinux"},`+
			`"machine-config":{"vcpu_count":1,"mem_size_mib":128},"cpu-config":null,"logger":null,`+
			`"drives":[{"drive_id":"rootfs","is_root_device":true}],"network-interfaces":[],"pmem":[],`+
			`"mmds-config":{"network_interfaces":["eth0"]},"memory-hotplug":{"total_size_mib":256}}`,
			(*firecracker.Client).GetVMConfig, firecracker.VMConfig{
				BootSource:        &firecracker.BootSource{KernelImagePath: "/vmlinux"},
				MachineConfig:     &firecracker.MachineConfig{VCPUCount: 1, MemSizeMiB: 128},
				Drives:            []firecracker.Drive{{DriveID: "rootfs", IsRootDevice: true}},
				NetworkInterfaces: []firecracker.NetworkInterface{},
				Pmem:              []firecracker.Pmem{},
				MMDSConfig:        &firecracker.MMDSConfig{NetworkInterfaces: []string{"eth0"}},
				MemoryHotplug:     &firecracker.MemoryHotplugConfig{TotalSizeMiB: 256},
			}),
		writeCase("RunAction", http.MethodPut, "/actions", `{"action_type":"InstanceStart"}`,
			(*firecracker.Client).RunAction, firecracker.ActionInstanceStart),
		writeCase("SetVMState", http.MethodPatch, "/vm", `{"state":"Paused"}`,
			(*firecracker.Client).SetVMState, firecracker.VMStatePaused),
	}
}

func configurationCases() []endpointCase {
	return []endpointCase{
		writeCase("PutBootSource", http.MethodPut, "/boot-source",
			`{"kernel_image_path":"/vmlinux","boot_args":"","initrd_path":"/initrd"}`,
			(*firecracker.Client).PutBootSource, firecracker.BootSource{
				KernelImagePath: "/vmlinux", BootArgs: ptr(""), InitrdPath: "/initrd",
			}),
		writeCase("PutCPUConfig", http.MethodPut, "/cpu-config",
			`{"kvm_capabilities":["!121"],"cpuid_modifiers":[{"leaf":"0x1","subleaf":"0x0","flags":0,`+
				`"modifiers":[{"register":"eax","bitmap":"0b01x1"}]}]}`,
			(*firecracker.Client).PutCPUConfig, firecracker.CPUConfig{
				KVMCapabilities: []string{"!121"},
				CPUIDModifiers: []firecracker.CPUIDLeafModifier{{
					Leaf: "0x1", Subleaf: "0x0", Modifiers: []firecracker.CPUIDRegisterModifier{{
						Register: firecracker.CPUIDRegisterEAX, Bitmap: "0b01x1",
					}},
				}},
			}),
		readCase("GetMachineConfig", "/machine-config", `{"vcpu_count":2,"mem_size_mib":256,"huge_pages":"None"}`,
			(*firecracker.Client).GetMachineConfig,
			firecracker.MachineConfig{VCPUCount: 2, MemSizeMiB: 256, HugePages: firecracker.HugePagesNone}),
		writeCase("PutMachineConfig", http.MethodPut, "/machine-config", `{"vcpu_count":2,"mem_size_mib":256}`,
			(*firecracker.Client).PutMachineConfig, firecracker.MachineConfig{VCPUCount: 2, MemSizeMiB: 256}),
		writeCase("PatchMachineConfig", http.MethodPatch, "/machine-config",
			`{"smt":false,"track_dirty_pages":false,"mem_size_mib":0}`,
			(*firecracker.Client).PatchMachineConfig, firecracker.MachineConfigPatch{
				SMT: ptr(false), TrackDirtyPages: ptr(false), MemSizeMiB: ptr(uint64(0)),
			}),
		writeCase("PutLogger", http.MethodPut, "/logger", `{"level":"Off","log_path":"/log","show_level":false}`,
			(*firecracker.Client).PutLogger, firecracker.Logger{
				Level: firecracker.LogLevelOff, LogPath: "/log", ShowLevel: ptr(false),
			}),
		writeCase("PutMetrics", http.MethodPut, "/metrics",
			`{"metrics_path":"/metrics","emit_id":true,"properties":{"owner":"sdk"}}`,
			(*firecracker.Client).PutMetrics,
			firecracker.Metrics{MetricsPath: "/metrics", EmitID: true, Properties: map[string]string{"owner": "sdk"}}),
		readCase("GetEnclaveConfig", "/enclave", `{"numa_nodes":[{"parent_numa":0,"vcpu_count":1,"mem_size_mib":128}]}`,
			(*firecracker.Client).GetEnclaveConfig, firecracker.EnclaveConfig{
				NUMANodes: []firecracker.EnclaveNUMANode{{VCPUCount: 1, MemSizeMiB: 128}},
			}),
		writeCase(
			"PutEnclaveConfig",
			http.MethodPut,
			"/enclave",
			`{"cpu_ids":[0,1],"direct_mode":true}`,
			(*firecracker.Client).PutEnclaveConfig,
			firecracker.EnclaveConfig{CPUIDs: []uint32{0, 1}, DirectMode: true},
		),
	}
}

func deviceCases() []endpointCase {
	return []endpointCase{
		writeCase("PutDrive", http.MethodPut, "/drives/rootfs", `{"drive_id":"rootfs","is_root_device":true,`+
			`"is_read_only":false,"path_on_host":"/rootfs.ext4","topology":{"physical_block_exp":0,`+
			`"alignment_offset":0,"min_io_size":0,"opt_io_size":0}}`,
			(*firecracker.Client).PutDrive, firecracker.Drive{
				DriveID: "rootfs", IsRootDevice: true, IsReadOnly: ptr(false), PathOnHost: "/rootfs.ext4",
				Topology: &firecracker.BlockTopology{},
			}),
		writeCase("PatchDrive", http.MethodPatch, "/drives/data_1", `{"drive_id":"data_1","path_on_host":"/data.ext4"}`,
			(*firecracker.Client).PatchDrive, firecracker.DrivePatch{DriveID: "data_1", PathOnHost: ptr("/data.ext4")}),
		writeCase("DeleteDrive", http.MethodDelete, "/drives/data_1", "", (*firecracker.Client).DeleteDrive, "data_1"),
		writeCase("PutPmem", http.MethodPut, "/pmem/mem0", `{"id":"mem0","path_on_host":"/pmem"}`,
			(*firecracker.Client).PutPmem, firecracker.Pmem{ID: "mem0", PathOnHost: "/pmem"}),
		writeCase(
			"PatchPmem",
			http.MethodPatch,
			"/pmem/mem0",
			`{"id":"mem0","rate_limiter":{"ops":{"size":5,"refill_time":10}}}`,
			(*firecracker.Client).PatchPmem,
			firecracker.PmemPatch{
				ID:          "mem0",
				RateLimiter: &firecracker.RateLimiter{Ops: &firecracker.TokenBucket{Size: 5, RefillTime: 10}},
			},
		),
		writeCase("DeletePmem", http.MethodDelete, "/pmem/mem0", "", (*firecracker.Client).DeletePmem, "mem0"),
		writeCase("PutNetworkInterface", http.MethodPut, "/network-interfaces/eth0",
			`{"iface_id":"eth0","host_dev_name":"tap0","guest_mac":"06:00:00:00:00:01","mtu":1500}`,
			(*firecracker.Client).PutNetworkInterface, firecracker.NetworkInterface{
				IfaceID: "eth0", HostDevName: "tap0", GuestMAC: "06:00:00:00:00:01", MTU: ptr(uint16(1500)),
			}),
		writeCase("PatchNetworkInterface", http.MethodPatch, "/network-interfaces/eth0",
			`{"iface_id":"eth0","tx_rate_limiter":{"bandwidth":{"size":0,"refill_time":0}}}`,
			(*firecracker.Client).PatchNetworkInterface, firecracker.NetworkInterfacePatch{
				IfaceID: "eth0", TXRateLimiter: &firecracker.RateLimiter{Bandwidth: &firecracker.TokenBucket{}},
			}),
		writeCase("DeleteNetworkInterface", http.MethodDelete, "/network-interfaces/eth0", "",
			(*firecracker.Client).DeleteNetworkInterface, "eth0"),
		writeCase(
			"PutVsock",
			http.MethodPut,
			"/vsock",
			`{"guest_cid":3,"uds_path":"/vsock.sock","dmb_size_mib":16}`,
			(*firecracker.Client).PutVsock,
			firecracker.Vsock{GuestCID: 3, UDSPath: "/vsock.sock", DMBSizeMiB: ptr(uint64(16))},
		),
		writeCase(
			"PutEntropy",
			http.MethodPut,
			"/entropy",
			`{}`,
			(*firecracker.Client).PutEntropy,
			firecracker.Entropy{},
		),
		writeCase("PutSerial", http.MethodPut, "/serial",
			`{"serial_out_path":"/serial","rate_limiter":{"size":1000,"refill_time":100}}`,
			(*firecracker.Client).PutSerial, firecracker.Serial{
				SerialOutPath: "/serial", RateLimiter: &firecracker.TokenBucket{Size: 1000, RefillTime: 100},
			}),
	}
}

func memoryCases() []endpointCase {
	return []endpointCase{
		readCase(
			"GetBalloon",
			"/balloon",
			`{"amount_mib":32,"deflate_on_oom":true,"stats_polling_interval_s":1}`,
			(*firecracker.Client).GetBalloon,
			firecracker.Balloon{AmountMiB: 32, DeflateOnOOM: true, StatsPollingInterval: 1},
		),
		writeCase(
			"PutBalloon",
			http.MethodPut,
			"/balloon",
			`{"amount_mib":32,"deflate_on_oom":false,"free_page_hinting":true}`,
			(*firecracker.Client).PutBalloon,
			firecracker.Balloon{AmountMiB: 32, FreePageHinting: true},
		),
		writeCase("PatchBalloon", http.MethodPatch, "/balloon", `{"amount_mib":0}`,
			(*firecracker.Client).PatchBalloon, firecracker.BalloonPatch{}),
		readCase("GetBalloonStats", "/balloon/statistics", `{"target_pages":8192,"actual_pages":16384,`+
			`"target_mib":32,"actual_mib":64,"swap_in":0,"alloc_stall":18446744073709551615}`,
			(*firecracker.Client).GetBalloonStats, firecracker.BalloonStats{
				TargetPages: 8192, ActualPages: 16384, TargetMiB: 32, ActualMiB: 64,
				SwapIn: ptr(uint64(0)), AllocStall: ptr(^uint64(0)),
			}),
		writeCase("PatchBalloonStats", http.MethodPatch, "/balloon/statistics", `{"stats_polling_interval_s":0}`,
			(*firecracker.Client).PatchBalloonStats, firecracker.BalloonStatsPatch{}),
		writeCase("StartBalloonHinting", http.MethodPatch, "/balloon/hinting/start", `{"acknowledge_on_stop":false}`,
			(*firecracker.Client).StartBalloonHinting, firecracker.BalloonHintingStart{AcknowledgeOnStop: ptr(false)}),
		readCase("GetBalloonHintingStatus", "/balloon/hinting/status", `{"host_cmd":5,"guest_cmd":null}`,
			(*firecracker.Client).GetBalloonHintingStatus, firecracker.BalloonHintingStatus{HostCmd: 5}),
		bodylessCase(
			"StopBalloonHinting",
			http.MethodPatch,
			"/balloon/hinting/stop",
			(*firecracker.Client).StopBalloonHinting,
		),
		readCase("GetMemoryHotplug", "/hotplug/memory", `{"total_size_mib":256,"slot_size_mib":128,`+
			`"block_size_mib":2,"plugged_size_mib":32,"requested_size_mib":64}`,
			(*firecracker.Client).GetMemoryHotplug, firecracker.MemoryHotplugStatus{
				TotalSizeMiB: 256, SlotSizeMiB: 128, BlockSizeMiB: 2, PluggedSizeMiB: 32, RequestedSizeMiB: 64,
			}),
		writeCase(
			"PutMemoryHotplug",
			http.MethodPut,
			"/hotplug/memory",
			`{"total_size_mib":256,"slot_size_mib":128}`,
			(*firecracker.Client).PutMemoryHotplug,
			firecracker.MemoryHotplugConfig{TotalSizeMiB: 256, SlotSizeMiB: ptr(uint32(128))},
		),
		writeCase("PatchMemoryHotplug", http.MethodPatch, "/hotplug/memory", `{"requested_size_mib":0}`,
			(*firecracker.Client).PatchMemoryHotplug, firecracker.MemoryHotplugPatch{}),
	}
}

func metadataAndSnapshotCases() []endpointCase {
	return []endpointCase{
		readCase("GetMMDS", "/mmds", `{"nested":[null,9007199254740993]}`, (*firecracker.Client).GetMMDS,
			map[string]any{"nested": []any{nil, json.Number("9007199254740993")}}),
		writeCase("PutMMDS", http.MethodPut, "/mmds", `{}`, (*firecracker.Client).PutMMDS, map[string]any{}),
		writeCase(
			"PatchMMDS",
			http.MethodPatch,
			"/mmds",
			`{"delete_me":null,"number":9007199254740993}`,
			(*firecracker.Client).PatchMMDS,
			map[string]any{"delete_me": nil, "number": json.Number("9007199254740993")},
		),
		writeCase("PutMMDSConfig", http.MethodPut, "/mmds/config",
			`{"network_interfaces":["eth0"],"version":"V2","ipv4_address":"169.254.169.254","imds_compat":true}`,
			(*firecracker.Client).PutMMDSConfig, firecracker.MMDSConfig{
				NetworkInterfaces: []string{"eth0"}, Version: firecracker.MMDSVersionV2,
				IPv4Address: "169.254.169.254", IMDSCompat: true,
			}),
		writeCase(
			"CreateSnapshot",
			http.MethodPut,
			"/snapshot/create",
			`{"snapshot_path":"/state","mem_file_path":"/memory",`+
				`"snapshot_type":"Diff","sync_snapshot_files":false}`,
			(*firecracker.Client).CreateSnapshot,
			firecracker.SnapshotCreateParams{
				SnapshotPath: "/state", MemFilePath: "/memory", SnapshotType: firecracker.SnapshotTypeDiff,
				SyncSnapshotFiles: ptr(false),
			},
		),
		writeCase("LoadSnapshot", http.MethodPut, "/snapshot/load", `{"snapshot_path":"/state",`+
			`"mem_backend":{"backend_type":"Uffd","backend_path":"/uffd"},"track_dirty_pages":true,"resume_vm":true,`+
			`"network_overrides":[{"iface_id":"eth0","host_dev_name":"tap1"}],"vsock_override":{"uds_path":"/vsock"},`+
			`"clock_realtime":true,"huge_pages":"2M"}`, (*firecracker.Client).LoadSnapshot,
			firecracker.SnapshotLoadParams{
				SnapshotPath:    "/state",
				TrackDirtyPages: true,
				ResumeVM:        true,
				ClockRealtime:   true,
				MemBackend: &firecracker.MemoryBackend{
					BackendType: firecracker.MemoryBackendUffd,
					BackendPath: "/uffd",
				},
				NetworkOverrides: []firecracker.NetworkOverride{{IfaceID: "eth0", HostDevName: "tap1"}},
				VsockOverride: &firecracker.VsockOverride{
					UDSPath: "/vsock",
				},
				HugePages: firecracker.SnapshotHugePages2M,
			}),
	}
}
