package firecracker_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/JianyueLab/firecracker-sdk"
)

func ExampleNewClient() {
	client, err := firecracker.NewClient("/run/firecracker/api.sock", firecracker.WithTimeout(5*time.Second))
	if err != nil {
		log.Print(err)
		return
	}
	defer client.CloseIdleConnections()

	version, err := client.GetVersion(context.Background())
	if err != nil {
		log.Print(err)
		return
	}
	fmt.Println(version.FirecrackerVersion)
}

func ExampleClient_Start() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := firecracker.NewClient("/run/firecracker/api.sock")
	if err != nil {
		log.Print(err)
		return
	}
	defer client.CloseIdleConnections()

	if err := configureAndStart(ctx, client); err != nil {
		log.Print(err)
	}
}

func configureAndStart(ctx context.Context, client *firecracker.Client) error {
	if err := client.PutMachineConfig(ctx, firecracker.MachineConfig{VCPUCount: 1, MemSizeMiB: 256}); err != nil {
		return err
	}
	bootArgs := "console=ttyS0 root=/dev/vda rw"
	if err := client.PutBootSource(ctx, firecracker.BootSource{
		KernelImagePath: "/vmlinux", BootArgs: &bootArgs,
	}); err != nil {
		return err
	}
	if err := client.PutDrive(ctx, firecracker.Drive{
		DriveID: "rootfs", IsRootDevice: true, PathOnHost: "/rootfs.ext4",
	}); err != nil {
		return err
	}
	return client.Start(ctx)
}

func ExampleAPIError() {
	client, err := firecracker.NewClient("/run/firecracker/api.sock")
	if err != nil {
		log.Print(err)
		return
	}
	defer client.CloseIdleConnections()

	if err := client.Pause(context.Background()); err != nil {
		var fault *firecracker.APIError
		if errors.As(err, &fault) {
			fmt.Printf("Firecracker returned HTTP %d: %s\n", fault.StatusCode, fault.Message)
			return
		}
		log.Print(err)
	}
}
