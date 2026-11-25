// Package firecracker provides a typed Go client for the local Firecracker microVM HTTP API.
//
// A client connects to the Unix socket of an already running Firecracker process.
// It does not launch the process, set up host resources, or resolve VM asset paths.
// Pass paths to the kernel, disk, and other assets as Firecracker sees them, including
// inside the jailer root when using jailer.
//
// The API contract is based on Firecracker v1.18.0, commit
// eaf83bb718a559d324613d566eaf776b31a62340. The [Swagger schema] describes 40
// operations. This package also exposes the three DELETE operations described in
// [device hotplugging]. For differences in the schema, such as partial machine updates,
// log levels, or bodyless device deletion, the implementation follows the tagged
// [server] and its tests. Host architecture, build features, and VM state still determine
// which operations Firecracker accepts.
//
// [Swagger schema]: https://github.com/firecracker-microvm/firecracker/blob/eaf83bb718a559d324613d566eaf776b31a62340/src/firecracker/swagger/firecracker.yaml
// [server]: https://github.com/firecracker-microvm/firecracker/tree/eaf83bb718a559d324613d566eaf776b31a62340/src/firecracker/src/api_server
// [device hotplugging]: https://github.com/firecracker-microvm/firecracker/blob/eaf83bb718a559d324613d566eaf776b31a62340/docs/device-hotplug.md
package firecracker
