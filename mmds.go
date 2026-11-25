package firecracker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// MMDSVersion selects the protocol that the metadata service exposes to the guest.
type MMDSVersion string

// The versions of the guest metadata protocol.
const (
	MMDSVersionV1 MMDSVersion = "V1"
	MMDSVersionV2 MMDSVersion = "V2"
)

// MMDSConfig configures which guest network interfaces can reach the metadata service.
type MMDSConfig struct {
	NetworkInterfaces []string    `json:"network_interfaces"`
	Version           MMDSVersion `json:"version,omitempty"`
	IPv4Address       string      `json:"ipv4_address,omitempty"`
	IMDSCompat        bool        `json:"imds_compat,omitempty"`
}

// GetMMDS reads a metadata document with a JSON object at its root.
// JSON numbers are returned as json.Number. Use GetMMDSRaw for other JSON values.
func (c *Client) GetMMDS(ctx context.Context) (map[string]any, error) {
	return get[map[string]any](ctx, c, "/mmds")
}

// GetMMDSRaw reads the metadata as JSON without requiring an object at its root.
// It returns the value supplied by Firecracker, which represents null metadata as an empty object.
func (c *Client) GetMMDSRaw(ctx context.Context) (json.RawMessage, error) {
	var value json.RawMessage
	if err := c.request(ctx, http.MethodGet, "/mmds", nil, &value, http.StatusOK); err != nil {
		return nil, err
	}
	return value, nil
}

// PutMMDS replaces the metadata document with a JSON object. Use an empty, non-nil map to set an empty document.
func (c *Client) PutMMDS(ctx context.Context, document map[string]any) error {
	return c.writeMMDS(ctx, http.MethodPut, document)
}

// PatchMMDS applies a JSON object as a merge patch. Nested nil values remove keys.
func (c *Client) PatchMMDS(ctx context.Context, patch map[string]any) error {
	return c.writeMMDS(ctx, http.MethodPatch, patch)
}

// PutMMDSConfig configures access to the guest metadata service before boot.
func (c *Client) PutMMDSConfig(ctx context.Context, config MMDSConfig) error {
	return c.write(ctx, http.MethodPut, "/mmds/config", config)
}

func (c *Client) writeMMDS(ctx context.Context, method string, document map[string]any) error {
	if document == nil {
		return fmt.Errorf("firecracker: %s /mmds: expected a JSON object, got nil", method)
	}
	return c.write(ctx, method, "/mmds", document)
}
