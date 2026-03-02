// Conductor Host App
// This app installs and manages the EndpointSecurity and NetworkExtension system extensions

import Cocoa
import SystemExtensions
import NetworkExtension

@main
class AppDelegate: NSObject, NSApplicationDelegate, OSSystemExtensionRequestDelegate {

    private var window: NSWindow!
    private var esStatusLabel: NSTextField!
    private var netStatusLabel: NSTextField!
    private var installAllButton: NSButton!
    private var uninstallAllButton: NSButton!

    private let esExtensionBundleID = "com.conductor.ConductorSystemExtension"
    private let netExtensionBundleID = "com.conductor.ConductorNetworkExtension"

    // Track which extension we're currently installing/uninstalling
    private var pendingExtensionID: String?

    func applicationDidFinishLaunching(_ aNotification: Notification) {
        setupWindow()
        checkExtensionStatus()
    }

    func applicationWillTerminate(_ aNotification: Notification) {
    }

    func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool {
        return true
    }

    private func setupWindow() {
        window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 450, height: 280),
            styleMask: [.titled, .closable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.center()
        window.title = "Conductor Security Extensions"
        window.makeKeyAndOrderFront(nil)

        let contentView = NSView(frame: window.contentView!.bounds)
        window.contentView = contentView

        // Title
        let titleLabel = NSTextField(labelWithString: "Conductor Security Extensions")
        titleLabel.font = NSFont.boldSystemFont(ofSize: 16)
        titleLabel.frame = NSRect(x: 20, y: 230, width: 410, height: 25)
        contentView.addSubview(titleLabel)

        // ES Status
        let esLabel = NSTextField(labelWithString: "EndpointSecurity (file/exec):")
        esLabel.font = NSFont.systemFont(ofSize: 12, weight: .medium)
        esLabel.frame = NSRect(x: 20, y: 195, width: 200, height: 20)
        contentView.addSubview(esLabel)

        esStatusLabel = NSTextField(labelWithString: "Checking...")
        esStatusLabel.frame = NSRect(x: 220, y: 195, width: 210, height: 20)
        esStatusLabel.isEditable = false
        esStatusLabel.isBordered = false
        esStatusLabel.backgroundColor = .clear
        contentView.addSubview(esStatusLabel)

        // Net Status
        let netLabel = NSTextField(labelWithString: "Network Filter (TCP/UDP):")
        netLabel.font = NSFont.systemFont(ofSize: 12, weight: .medium)
        netLabel.frame = NSRect(x: 20, y: 168, width: 200, height: 20)
        contentView.addSubview(netLabel)

        netStatusLabel = NSTextField(labelWithString: "Checking...")
        netStatusLabel.frame = NSRect(x: 220, y: 168, width: 210, height: 20)
        netStatusLabel.isEditable = false
        netStatusLabel.isBordered = false
        netStatusLabel.backgroundColor = .clear
        contentView.addSubview(netStatusLabel)

        // Separator
        let separator = NSBox()
        separator.boxType = .separator
        separator.frame = NSRect(x: 20, y: 155, width: 410, height: 1)
        contentView.addSubview(separator)

        // Install All button
        installAllButton = NSButton(title: "Install All Extensions", target: self, action: #selector(installAllExtensions))
        installAllButton.frame = NSRect(x: 20, y: 110, width: 190, height: 32)
        installAllButton.bezelStyle = .rounded
        contentView.addSubview(installAllButton)

        // Uninstall All button
        uninstallAllButton = NSButton(title: "Uninstall All Extensions", target: self, action: #selector(uninstallAllExtensions))
        uninstallAllButton.frame = NSRect(x: 230, y: 110, width: 190, height: 32)
        uninstallAllButton.bezelStyle = .rounded
        contentView.addSubview(uninstallAllButton)

        // Info label
        let infoLabel = NSTextField(wrappingLabelWithString: "These extensions monitor AI agent file access and network traffic. macOS will prompt you to approve each extension in System Settings. The network filter also requires approval in System Settings > Network.")
        infoLabel.frame = NSRect(x: 20, y: 10, width: 410, height: 90)
        infoLabel.font = NSFont.systemFont(ofSize: 11)
        infoLabel.textColor = .secondaryLabelColor
        contentView.addSubview(infoLabel)
    }

    private func checkExtensionStatus() {
        // Check ES extension
        let esSocketPath = "/tmp/conductor-es.sock"
        if FileManager.default.fileExists(atPath: esSocketPath) {
            esStatusLabel.stringValue = "Running"
            esStatusLabel.textColor = .systemGreen
        } else {
            esStatusLabel.stringValue = "Not running"
            esStatusLabel.textColor = .secondaryLabelColor
        }

        // Check network filter extension
        let netSocketPath = "/tmp/conductor-net.sock"
        if FileManager.default.fileExists(atPath: netSocketPath) {
            netStatusLabel.stringValue = "Running"
            netStatusLabel.textColor = .systemGreen
        } else {
            netStatusLabel.stringValue = "Not running"
            netStatusLabel.textColor = .secondaryLabelColor
        }
    }

    // MARK: - Install / Uninstall

    @objc private func installAllExtensions() {
        installAllButton.isEnabled = false

        // Install ES extension first, then network extension in the callback
        installExtension(bundleID: esExtensionBundleID)
    }

    @objc private func uninstallAllExtensions() {
        uninstallAllButton.isEnabled = false

        uninstallExtension(bundleID: esExtensionBundleID)
    }

    private func installExtension(bundleID: String) {
        pendingExtensionID = bundleID

        if bundleID == esExtensionBundleID {
            esStatusLabel.stringValue = "Installing..."
            esStatusLabel.textColor = .systemOrange
        } else {
            netStatusLabel.stringValue = "Installing..."
            netStatusLabel.textColor = .systemOrange
        }

        let request = OSSystemExtensionRequest.activationRequest(
            forExtensionWithIdentifier: bundleID,
            queue: .main
        )
        request.delegate = self
        OSSystemExtensionManager.shared.submitRequest(request)
    }

    private func uninstallExtension(bundleID: String) {
        pendingExtensionID = bundleID

        if bundleID == esExtensionBundleID {
            esStatusLabel.stringValue = "Uninstalling..."
            esStatusLabel.textColor = .systemOrange
        } else {
            netStatusLabel.stringValue = "Uninstalling..."
            netStatusLabel.textColor = .systemOrange
        }

        let request = OSSystemExtensionRequest.deactivationRequest(
            forExtensionWithIdentifier: bundleID,
            queue: .main
        )
        request.delegate = self
        OSSystemExtensionManager.shared.submitRequest(request)
    }

    private func activateNetworkFilter() {
        let filterManager = NEFilterManager.shared()
        filterManager.loadFromPreferences { [weak self] error in
            if let error = error {
                NSLog("Failed to load filter preferences: \(error)")
                return
            }

            filterManager.localizedDescription = "Conductor Network Monitor"
            filterManager.isEnabled = true

            // Configure the filter for socket flows
            let filterProviderConfig = NEFilterProviderConfiguration()
            filterProviderConfig.filterSockets = true
            filterProviderConfig.filterPackets = false
            filterManager.providerConfiguration = filterProviderConfig

            filterManager.saveToPreferences { error in
                DispatchQueue.main.async {
                    if let error = error {
                        NSLog("Failed to save filter preferences: \(error)")
                        self?.netStatusLabel.stringValue = "Config error"
                        self?.netStatusLabel.textColor = .systemRed
                    } else {
                        NSLog("Network filter configuration saved")
                        self?.netStatusLabel.stringValue = "Installed"
                        self?.netStatusLabel.textColor = .systemGreen
                    }
                }
            }
        }
    }

    // MARK: - OSSystemExtensionRequestDelegate

    func request(_ request: OSSystemExtensionRequest, actionForReplacingExtension existing: OSSystemExtensionProperties, withExtension ext: OSSystemExtensionProperties) -> OSSystemExtensionRequest.ReplacementAction {
        return .replace
    }

    func requestNeedsUserApproval(_ request: OSSystemExtensionRequest) {
        DispatchQueue.main.async {
            let extName = request.identifier == self.esExtensionBundleID ? "EndpointSecurity" : "Network Filter"

            if request.identifier == self.esExtensionBundleID {
                self.esStatusLabel.stringValue = "Waiting for approval..."
                self.esStatusLabel.textColor = .systemOrange
            } else {
                self.netStatusLabel.stringValue = "Waiting for approval..."
                self.netStatusLabel.textColor = .systemOrange
            }

            let alert = NSAlert()
            alert.messageText = "\(extName) Approval Required"
            alert.informativeText = "Please approve the Conductor \(extName) extension in System Settings > Privacy & Security."
            alert.alertStyle = .informational
            alert.addButton(withTitle: "Open System Settings")
            alert.addButton(withTitle: "Later")

            if alert.runModal() == .alertFirstButtonReturn {
                if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?General") {
                    NSWorkspace.shared.open(url)
                }
            }
        }
    }

    func request(_ request: OSSystemExtensionRequest, didFinishWithResult result: OSSystemExtensionRequest.Result) {
        DispatchQueue.main.async {
            let isES = request.identifier == self.esExtensionBundleID
            let statusLabel = isES ? self.esStatusLabel! : self.netStatusLabel!

            switch result {
            case .completed:
                statusLabel.stringValue = "Installed"
                statusLabel.textColor = .systemGreen

                // If we just installed the network extension, activate the filter manager
                if !isES {
                    self.activateNetworkFilter()
                }

                // If we just installed ES, continue to install network extension
                if isES && self.installAllButton.isEnabled == false {
                    self.installExtension(bundleID: self.netExtensionBundleID)
                }

                // If we just uninstalled ES, continue to uninstall network extension
                if isES && self.uninstallAllButton.isEnabled == false {
                    self.uninstallExtension(bundleID: self.netExtensionBundleID)
                    return
                }

                // Re-enable buttons after final extension
                if !isES {
                    self.installAllButton.isEnabled = true
                    self.uninstallAllButton.isEnabled = true
                }

            case .willCompleteAfterReboot:
                statusLabel.stringValue = "Needs reboot"
                statusLabel.textColor = .systemOrange
                self.installAllButton.isEnabled = true
                self.uninstallAllButton.isEnabled = true

            @unknown default:
                statusLabel.stringValue = "Unknown"
                self.checkExtensionStatus()
                self.installAllButton.isEnabled = true
                self.uninstallAllButton.isEnabled = true
            }
        }
    }

    func request(_ request: OSSystemExtensionRequest, didFailWithError error: Error) {
        DispatchQueue.main.async {
            let isES = request.identifier == self.esExtensionBundleID
            let statusLabel = isES ? self.esStatusLabel! : self.netStatusLabel!
            let extName = isES ? "EndpointSecurity" : "Network Filter"

            statusLabel.stringValue = "Error"
            statusLabel.textColor = .systemRed
            self.installAllButton.isEnabled = true
            self.uninstallAllButton.isEnabled = true

            let alert = NSAlert()
            alert.messageText = "\(extName) Error"
            alert.informativeText = error.localizedDescription
            alert.alertStyle = .warning
            alert.addButton(withTitle: "OK")
            alert.runModal()
        }
    }
}
