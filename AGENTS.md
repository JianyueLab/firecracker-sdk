# Firecracker SDK

## Project Context

This Go SDK talks directly to a running Firecracker instance over its local Unix API socket. The root package exposes typed operations, while the caller owns Firecracker processes and host resources.

## API Contract

Target Firecracker v1.18.0 at `eaf83bb718a559d324613d566eaf776b31a62340`. Use the pinned Swagger schema as the baseline and the same revision's server implementation and tests to resolve discrepancies. Package GoDoc links to the upstream sources. Keep the wire contract tests in sync when changing endpoints or their request models.

## Workflows

Run `task check` before handing off a change. On Linux, run `task test:integration` with `FIRECRACKER_SOCKET` set to an existing v1.18.0 instance to verify read-only API calls.

## Project Constraints

Use English for repository content, including code comments, documentation, and commit messages. The SDK uses only the Go standard library.
