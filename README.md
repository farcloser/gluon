# Gluon

**Manifest-driven container image synchronization, auditing, and vulnerability scanning.**

Gluon is a declarative tool for managing container image workflows across registries,
using JSON manifest files to define which images to sync, where to sync them,
and how to audit and scan them.

Gluon is built on the [Quark SDK](https://github.com/farcloser/quark), providing an opinionated workflow for image mirroring
and management.

## Table of Contents

- [Features](#features)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [The Manifest](#the-manifest)
- [Commands](#commands)
- [Workflows](#workflows)
- [Security](#security)
- [Configuration](#configuration)
- [Development](#development)
- [License](#license)

## Features

- **Declarative Manifest**: a JSON file defines all images, credentials, and security policies
- **Security Automation**: Integrated Trivy scanning and Dockle auditing per image
- **Multi-Registry**: Support any OCI-compliant registry (Docker Hub, GHCR, etc.)
- **1Password Integration**: Credentials management via 1Password CLI
- **Digest Tracking**: Immutable source and destination digest verification

## Installation

### Prerequisites

- Go 1.24 or later
- [1Password CLI](https://developer.1password.com/docs/cli) configured and authenticated
- Docker (for Trivy/Dockle execution)

### Using go install

```bash
go install github.com/farcloser/gluon/cmd/gluon@latest
```

### From Source

```bash
git clone https://github.com/farcloser/gluon
cd gluon
make install
```

## Quick Start

### 1. Create a Manifest

Create `gluon.json` with your registry credentials:

```json
{
  "credentials": [
    "op://Security/docker.ro",
    "op://Security/ghcr.rw"
  ],
  "images": []
}
```

Credential references must point to 1Password items with fields: `username`, `password`, `domain`.

### 2. Add Images

Add images interactively:

```bash
gluon add --from docker.io/library/alpine --to ghcr.io/yourorg/alpine:v3
```

If source version is `latest` or omitted, gluon prompts for tag selection from available tags.

### 3. Sync Images

Sync all images from source to destination with audit and scan:

```bash
gluon sync
```

- Copies images from source to destination registries
- Runs Dockle security audits
- Runs Trivy vulnerability scans
- Updates manifest with destination digests

### 4. Check for Updates

Check for available updates without modifying anything:

```bash
gluon outdated
```

### 5. Update Images

Update all non-pinned images to latest versions:

```bash
gluon update
```

## Manifest

### Structure

```json
{
  "credentials": [
    "op://Security/docker.ro",
    "op://Security/ghcr.rw"
  ],
  "images": [
    {
      "name": "vector",
      "source": {
        "domain": "docker.io",
        "name": "timberio/vector",
        "version": "0.51.0-distroless-static",
        "digest": "sha256:e808f28a3f96cac967b08185b8ef504077aa58a35ad34b7f19ab931ec2c518ef",
        "pinned": false
      },
      "destination": {
        "domain": "ghcr.io",
        "name": "farcloser/vector",
        "version": "v0",
        "digest": "sha256:fa91645f7ca1fbb3e10a103acfcb6832228578d2d3746b79de9582a1a95335e9"
      },
      "audit": {
        "enabled": true,
        "ignoreChecks": [
          "CIS-DI-0005",
          "CIS-DI-0006"
        ]
      },
      "scan": {
        "enabled": true,
        "severities": [
          {
            "level": "CRITICAL",
            "action": "error"
          },
          {
            "level": "HIGH",
            "action": "warn"
          }
        ]
      }
    }
  ]
}
```

### Field Reference

#### Credentials

Array of 1Password secret references. Each reference must point to an item with:
- `username`: Registry username
- `password`: Registry password
- `domain`: Registry domain (e.g., `docker.io`, `ghcr.io`)

#### Image Configuration

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | Yes | Human-readable name |
| `source.domain` | string | Yes | Source registry domain |
| `source.name` | string | Yes | Source image path |
| `source.version` | string | Yes | Source tag |
| `source.digest` | string | Yes | Immutable source digest (security requirement) |
| `source.pinned` | boolean | No | If true, skip automatic updates (default: false) |
| `destination.domain` | string | Yes | Destination registry domain |
| `destination.name` | string | Yes | Destination image path |
| `destination.version` | string | Yes | Destination tag |
| `destination.digest` | string | No | Populated after sync |
| `audit.enabled` | boolean | Yes | Enable Dockle auditing |
| `audit.ignoreChecks` | string[] | No | Dockle check codes to ignore |
| `scan.enabled` | boolean | Yes | Enable Trivy scanning |
| `scan.severities` | object[] | No | Severity level actions |

#### Severity Actions

| Level | Action | Description |
|-------|--------|-------------|
| `CRITICAL` | `error` | Fail execution |
| `HIGH` | `error` | Fail execution |
| `HIGH` | `warn` | Log warning, continue |
| `MEDIUM` | `info` | Log info, continue |

## Commands

### `gluon add`

Add a new image to the manifest.

```bash
gluon add --from <source> --to <destination> [--manifest <path>]
```

**Options:**
- `--from, -f`: Source image reference (e.g., `docker.io/library/alpine:3.20`)
- `--to, -t`: Destination image reference (e.g., `ghcr.io/org/alpine:v3`)
- `--manifest, -m`: Path to manifest file (default: `gluon.json`)

**Interactive Tag Selection:**

If source version is `latest` or omitted, gluon lists all available tags in reverse alphabetical order and prompts for selection.

**Behavior:**
1. Parse source and destination references
2. Load manifest and authenticate with registries
3. Prompt for tag selection if needed
4. Check for duplicate image entries
5. Fetch source digest
6. Add image to manifest with defaults:
   - `audit.enabled: true`
   - `scan.enabled: true`
   - `scan.severities: [{"level": "HIGH", "action": "error"}]`
7. Save manifest
8. Sync, audit, and scan the new image
9. Update manifest with destination digest

**Example:**
```bash
# Add with specific version
gluon add --from docker.io/library/debian:trixie-slim --to ghcr.io/org/debian:v13

# Add with interactive tag selection
gluon add --from docker.io/timberio/vector:latest --to ghcr.io/org/vector:v0
```

### `gluon sync`

Sync all images from source to destination.

```bash
gluon sync [--manifest <path>]
```

**Options:**
- `--manifest, -m`: Path to manifest file (default: `gluon.json`)

**Behavior:**
1. Load manifest
2. For each image:
   - Copy from source to destination
   - Run Dockle audit (if enabled)
   - Run Trivy scan (if enabled)
3. Update manifest with destination digests
4. Save manifest

**Use Cases:**
- Initial deployment of all images
- Re-sync after registry changes
- Force re-audit/re-scan

**Example:**
```bash
gluon sync
gluon sync --manifest production.json
```

### `gluon update`

Check for updates and sync updated images.

```bash
gluon update [--manifest <path>]
```

**Options:**
- `--manifest, -m`: Path to manifest file (default: `gluon.json`)

**Behavior:**
1. For each image: check for newer versions
2. Skip pinned images (log warnings if updates available)
3. Update manifest with new versions and digests
4. Sync updated images to destination
5. Run audit and scan on updated images
6. Update manifest with destination digests
7. Print summary (updated, pinned, skipped counts)

**Pinned Images:**

Images with `source.pinned: true` are skipped, but gluon logs available updates for manual review.

**Example:**
```bash
gluon update

# Example output:
# 12:14AM INF checking for updates image=vector
# 12:14AM WRN UPDATE AVAILABLE (but image is pinned) current=0.50.0-distroless-static image=vector latest=0.51.0-distroless-static
# 12:14AM INF checking for updates image=caddy
# 12:14AM INF Up to date tag=docker.io/caddy:2.10.2-alpine
# 12:14AM INF Update complete mismatch=0 pinned=1 updated=0
```

### `gluon outdated`

Check for outdated images without modifying manifest.

```bash
gluon outdated [--manifest <path>]
```

**Options:**
- `--manifest, -m`: Path to manifest file (default: `gluon.json`)

**Behavior:**
1. For each image: check for newer versions
2. Log warnings for outdated images
3. No manifest modifications

**Use Cases:**
- CI/CD checks
- Monitoring dashboards
- Manual review before updating

**Example:**
```bash
gluon outdated

# Example output:
# 12:14AM INF checking for updates image=vector
# 12:14AM WRN � UPDATE AVAILABLE current=0.50.0 image=vector latest=0.51.0
```

### `gluon build`

Execute custom Quark plans (advanced).

```bash
gluon build --plan <path>
```

**Options:**
- `--plan, -p`: Path to Go file or directory containing a plan

**Behavior:**
- If path is a directory: `go run .`
- If path is a file: `go run <file>`

**Use Cases:**
- Custom image processing workflows
- Advanced Quark SDK usage
- One-off operations

**Example:**
```bash
gluon build --plan ./custom-plan.go
gluon build --plan ./plans/experimental/
```

## Workflows

### Mirror Public Images to Private Registry

1. **Initial Setup:**

```bash
# Add images
gluon add --from docker.io/library/alpine:3.20 --to ghcr.io/company/alpine:v3
gluon add --from docker.io/library/nginx:1.27 --to ghcr.io/company/nginx:v1
gluon add --from docker.io/timberio/vector:latest --to ghcr.io/company/vector:v0

# Initial sync
gluon sync
```

2. **Regular Updates (Weekly):**

```bash
# Check for updates
gluon outdated

# Review and update
gluon update

# Or sync specific images manually
```

3. **Pin Production-Critical Images:**

Edit `gluon.json`:
```json
{
  "source": {
    "pinned": true,
    "version": "1.27.4",
    "digest": "sha256:..."
  }
}
```

### CI/CD Integration

**Pre-deployment Check:**
```bash
#!/bin/bash
set -e

# Ensure images are up to date
gluon outdated

# Sync all images (fails on audit/scan violations)
gluon sync
```

**Weekly Update Job:**
```bash
#!/bin/bash
set -e

# Check for and apply updates
gluon update

# Commit manifest changes
git add gluon.json
git commit -m "Update container images"
git push
```

### Handling Security Vulnerabilities

When Trivy finds critical vulnerabilities:

1. **Review the scan output:**
   ```bash
   gluon sync  # Detailed vulnerability output in logs
   ```

2. **Options:**
   - Update to newer version: `gluon update`
   - Pin and accept risk: Set `source.pinned: true`
   - Adjust severity actions: Change `scan.severities` to `warn` or `info`

3. **Ignore specific CVEs** (if false positive):

   Trivy doesn't support ignore in gluon currently. Use Quark SDK directly for custom filtering.

## Security

### Digest-First Security Model

Gluon enforces immutable digests for source images:

- Source images **must** have digests (enforced by Quark SDK)
- Prevents tag mutation attacks
- Destination digests computed locally for verification

### Credential Security

- No credentials stored in manifest
- 1Password CLI retrieves credentials at runtime
- Credentials stored in memory only during execution
- Registry authentication scoped per operation

### Audit and Scan

**Dockle Auditing:**
- CIS Docker Benchmark compliance
- Configurable ignore checks per image
- Fails on FATAL and WARN issues (strict mode)

**Trivy Scanning:**
- Vulnerability detection in OS packages and application dependencies
- Configurable severity thresholds per image
- Action levels: `error` (fail), `warn` (continue), `info` (log)

### Pin Management

Pin critical production images to prevent automatic updates:

```json
{
  "source": {
    "pinned": true,
    "version": "2.10.2-alpine",
    "digest": "sha256:..."
  }
}
```

Benefits:
- Manual review before updates
- Prevent breaking changes
- Control update cadence
- Still get update notifications via `gluon outdated`

## Configuration

### 1Password Setup

Create 1Password items with the following fields:

| Field | Value             | Example |
|-------|-------------------|---------|
| `username` | Registry username | `robot$token` |
| `password` | Registry token    | `ghp_xxx...` |
| `domain` | Registry domain   | `ghcr.io` |

Reference in manifest:
```json
{
  "credentials": [
    "op://Security/ghcr.rw"
  ]
}
```

### Audit Configuration

**Ignore Specific Checks:**

```json
{
  "audit": {
    "enabled": true,
    "ignoreChecks": [
      "CIS-DI-0001",  // Create a user for the container
      "CIS-DI-0005",  // Enable Content trust for Docker
      "CIS-DI-0006"   // Add HEALTHCHECK instruction
    ]
  }
}
```

**Common Ignore Patterns:**

- `CIS-DI-0001`: Images that require root
- `CIS-DI-0005`: Registries without content trust
- `CIS-DI-0006`: Images without health checks
- `DKL-DI-0005`: Specific Dockle checks

**Disable Auditing:**

```json
{
  "audit": {
    "enabled": false
  }
}
```

### Scan Configuration

**Severity Thresholds:**

```json
{
  "scan": {
    "enabled": true,
    "severities": [
      {"level": "CRITICAL", "action": "error"},
      {"level": "HIGH", "action": "warn"},
      {"level": "MEDIUM", "action": "info"}
    ]
  }
}
```

**Fail on Critical Only:**

```json
{
  "scan": {
    "enabled": true,
    "severities": [
      {"level": "CRITICAL", "action": "error"}
    ]
  }
}
```

**Disable Scanning:**

```json
{
  "scan": {
    "enabled": false
  }
}
```

## Development

### Prerequisites

- Go 1.24+
- Docker
- 1Password CLI
- Make

### Build

```bash
make build         # Build to ./bin/gluon
make install       # Install to $GOPATH/bin
make clean         # Remove ./bin/
```

### Linting

```bash
make lint          # Run all linters
make fix           # Auto-fix issues
```

Includes:
- `golangci-lint` (Go linting)
- `yamllint` (YAML validation)
- `shellcheck` (Shell script linting)
- Git commit validation
- License headers check

### Testing

```bash
make test          # All tests
make unit          # Unit tests + race detection + benchmarks
```

### Project Structure

```
gluon/
├── cmd/gluon/          # CLI entry point
│   └── main.go         # Command routing
├── plans/              # Command implementations
│   ├── add/            # Interactive image addition
│   ├── sync/           # Sync workflow
│   ├── update/         # Update workflow
│   └── outdated/       # Version checking
├── helpers/            # Shared utilities
│   ├── images.go       # Manifest I/O
│   ├── sync.go         # Audit/scan helpers
│   └── secrets.go      # Credential retrieval
├── gluon.json          # Example manifest
├── Makefile            # Build automation
└── README.md           # This file
```

## Comparison: Gluon vs Quark

| Aspect | Quark SDK | Gluon |
|--------|-----------|-------|
| **Interface** | Go API (code) | JSON manifest + CLI |
| **Abstraction** | Low-level primitives | High-level workflows |
| **State Management** | No persistence | Manifest tracks state |
| **Interactive** | No | Yes (tag selection) |
| **Use Case** | Custom pipelines | Standard sync patterns |
| **Learning Curve** | Steep | Gentle |

**When to use Gluon:**
- Standard sync workflows (public / private)
- Declarative configuration preferred
- Team needs simple CLI tool

**When to use Quark:**
- Custom image processing workflows
- Programmatic control required
- Integration with other Go code

## Limitations

- **Sequential Execution**: Operations run one at a time (Quark SDK limitation)
- **Single Process**: No concurrent manifest modifications
- **1Password Required**: No alternative credential sources
- **No Rollback**: Manifest updates are immediate
- **No Image Building**: Only syncs existing images (use Quark for builds)
- **Version Detection**: Only supports numeric semver tags (e.g., doesn't work with Debian codenames like "trixie")

## License

[MIT License](LICENSE)

## Contributing

Contributions welcome! Please:

1. Fork the repository
2. Create a feature branch
3. Add tests for new functionality
4. Run `make lint` and `make test`
5. Submit a pull request

## Support

- **Issues**: [GitHub Issues](https://github.com/farcloser/gluon/issues)
- **Documentation**: [Quark SDK Docs](https://github.com/farcloser/quark)
- **Security**: Report vulnerabilities to security@farcloser.com

---

**Built with [Quark SDK](https://github.com/farcloser/quark)**
