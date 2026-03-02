# Conductor macOS System Extensions

This directory contains two macOS System Extensions for monitoring and controlling AI agent operations:

1. **ConductorSystemExtension** — EndpointSecurity client for file/exec/process monitoring with blocking
2. **ConductorNetworkExtension** — NEFilterDataProvider for TCP/UDP network flow monitoring with blocking

## Architecture

```
ConductorExtension.app (host app)
├── ConductorSystemExtension     (ES client - file/exec/process monitoring + blocking)
│         │
│         └── /tmp/conductor-es.sock   → eswatch.Client (Go)
│
└── ConductorNetworkExtension    (NEFilterDataProvider - TCP/UDP flow monitoring + blocking)
          │
          └── /tmp/conductor-net.sock  → netfilter.Client (Go)
                                              │
                                        Event Bus (Go)
```

Both extensions communicate with the Go process over separate Unix sockets and publish events to the shared event bus.

## Requirements

### 1. Apple Developer Program Membership

You need an active Apple Developer Program membership ($99/year):
https://developer.apple.com/programs/

### 2. Entitlements

**EndpointSecurity** (`com.apple.developer.endpoint-security.client`):
- Requires manual approval from Apple
- Request at: https://developer.apple.com/contact/request/system-extension/

**NetworkExtension** (`com.apple.developer.networking.networkextension` with `content-filter-provider-systemextension`):
- Available to all developers — no special approval needed
- Enable the "Network Extensions" capability in Xcode and check `content-filter-provider`

### 3. Developer ID Certificate

You'll need a "Developer ID Application" certificate for code signing:

1. Open Xcode → Preferences → Accounts
2. Select your team
3. Click "Manage Certificates"
4. Create a "Developer ID Application" certificate

## Building

### Step 1: Create Xcode Project

```bash
# Open Xcode and create new project
# Choose: macOS → App
# Product Name: ConductorExtension
# Bundle Identifier: com.conductor.ConductorExtension
# Team: Your Development Team
```

### Step 2: Add System Extension Targets

**EndpointSecurity extension:**
1. File → New → Target → macOS → System Extension
2. Product Name: ConductorSystemExtension
3. Bundle Identifier: com.conductor.ConductorSystemExtension

**Network filter extension:**
1. File → New → Target → macOS → System Extension
2. Product Name: ConductorNetworkExtension
3. Bundle Identifier: com.conductor.ConductorNetworkExtension

### Step 3: Copy Source Files

**ConductorExtension (Host App)**:
- `ConductorExtension/AppDelegate.swift`
- `ConductorExtension/Info.plist`
- `ConductorExtension/ConductorExtension.entitlements`

**ConductorSystemExtension (ES Extension)**:
- `ConductorSystemExtension/main.swift`
- `ConductorSystemExtension/Info.plist`
- `ConductorSystemExtension/ConductorSystemExtension.entitlements`

**ConductorNetworkExtension (Network Filter Extension)**:
- `ConductorNetworkExtension/FilterDataProvider.swift`
- `ConductorNetworkExtension/Info.plist`
- `ConductorNetworkExtension/ConductorNetworkExtension.entitlements`

### Step 4: Configure Signing

For each target:
1. Signing & Capabilities → Team: Your team
2. Signing & Capabilities → Signing Certificate: Developer ID Application
3. Add the appropriate entitlements file

For the host app, also add the "Network Extensions" capability:
1. Signing & Capabilities → + Capability → Network Extensions
2. Check "Content Filter Provider"

### Step 5: Build

```bash
xcodebuild -project ConductorExtension.xcodeproj \
  -scheme ConductorExtension \
  -configuration Release \
  CODE_SIGN_IDENTITY="Developer ID Application: Your Name (TEAM_ID)"
```

## Installation

1. Build the app in Release mode
2. Copy `ConductorExtension.app` to `/Applications/`
3. Run the app
4. Click "Install All Extensions"
5. macOS will prompt you to approve each extension:
   - **EndpointSecurity**: System Settings → Privacy & Security → Security → Allow
   - **Network Filter**: System Settings → Network → Filters → Allow "Conductor Network Monitor"

### Verify Installation

```bash
# Check if extensions are loaded
systemextensionsctl list

# Should show both:
# --- com.conductor.ConductorSystemExtension    [activated enabled]
# --- com.conductor.ConductorNetworkExtension   [activated enabled]
```

## Usage with Conductor

Once both extensions are installed and running:

```bash
./conductor run claude

# Output should show:
# Conductor: ES monitoring -> enabled (file/exec blocking)
# Conductor: network filter -> enabled (flow blocking)
```

If either extension is not available, Conductor degrades gracefully:

```bash
# Without extensions:
# Conductor: ES monitoring -> disabled (...)
# Conductor: network filter -> disabled (...)
```

## Development Without Entitlement

While waiting for Apple's EndpointSecurity approval, you can:

1. **Disable SIP** (development only, NOT recommended for production)
2. **Use a development provisioning profile** (limited testing only)

The network filter extension does **not** require special approval and can be developed immediately.

### SIP Disabled Development (DANGER)

```bash
# Boot into Recovery Mode (Cmd+R on Intel, hold power on M1)
# Open Terminal and run:
csrutil disable

# After reboot:
systemextensionsctl developer on
```

**WARNING**: This disables important security features. Only use on dedicated test machines.

## Troubleshooting

### Extension Won't Load

1. Check SIP status: `csrutil status`
2. Verify code signing: `codesign -dv --verbose=4 ConductorExtension.app`
3. Check system log: `log show --predicate 'subsystem == "com.apple.systemextensions"' --last 5m`

### Permission Denied

1. Ensure entitlements are in your provisioning profile
2. Verify the entitlements file is properly linked in Xcode
3. Check that the certificate matches the entitlement approval

### Socket Connection Failed

1. Verify extensions are running: `ps aux | grep Conductor`
2. Check sockets exist: `ls -la /tmp/conductor-es.sock /tmp/conductor-net.sock`
3. Verify permissions: sockets should be mode 666

### Network Filter Not Intercepting Traffic

1. Check System Settings → Network → Filters
2. Ensure "Conductor Network Monitor" is enabled
3. Verify the NEFilterManager configuration was saved (check console logs)

## References

- [EndpointSecurity Framework](https://developer.apple.com/documentation/endpointsecurity)
- [NetworkExtension Framework](https://developer.apple.com/documentation/networkextension)
- [Content Filter Providers](https://developer.apple.com/documentation/networkextension/content-filter-providers)
- [System Extensions](https://developer.apple.com/documentation/systemextensions)
- [TN3134: Network Extension Provider Deployment](https://developer.apple.com/documentation/technotes/tn3134-network-extension-provider-deployment)
- [Configuring Network Extensions](https://developer.apple.com/documentation/xcode/configuring-network-extensions)
