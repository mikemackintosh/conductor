// Conductor NetworkExtension Content Filter
// Monitors TCP/UDP flows from tracked AI agent processes
// Communicates with the Go daemon via Unix socket at /tmp/conductor-net.sock

import Foundation
import NetworkExtension

// MARK: - Configuration

struct NetFilterConfig {
    static let socketPath = "/tmp/conductor-net.sock"
}

// MARK: - Flow Event

struct NetworkFlowEvent: Codable {
    let type: String        // "net_connect" or "net_send"
    let timestamp: Date
    let pid: Int32
    let remoteAddr: String
    let remotePort: UInt16
    let localAddr: String
    let localPort: UInt16
    let `protocol`: String  // "tcp" or "udp"
    let hostname: String
    let allowed: Bool

    enum CodingKeys: String, CodingKey {
        case type, timestamp, pid
        case remoteAddr = "remote_addr"
        case remotePort = "remote_port"
        case localAddr = "local_addr"
        case localPort = "local_port"
        case `protocol`, hostname, allowed
    }
}

// MARK: - PID Tracker (shared with ES extension pattern)

class PIDTracker {
    private var trackedPIDs = Set<Int32>()
    private var allPIDs = [Int32: Int32]() // child -> parent
    private let lock = NSLock()

    func addPID(_ pid: Int32) {
        lock.lock()
        defer { lock.unlock() }
        trackedPIDs.insert(pid)
        allPIDs[pid] = 0
    }

    func removePID(_ pid: Int32) {
        lock.lock()
        defer { lock.unlock() }
        trackedPIDs.remove(pid)
    }

    func addChild(_ child: Int32, parent: Int32) {
        lock.lock()
        defer { lock.unlock() }
        if trackedPIDs.contains(parent) || allPIDs[parent] != nil {
            allPIDs[child] = parent
        }
    }

    func isTracked(_ pid: Int32) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        return trackedPIDs.contains(pid) || allPIDs[pid] != nil
    }
}

// MARK: - IPC Client

class IPCClient {
    private var socket: Int32 = -1
    private let socketPath: String
    private var connected = false
    private let lock = NSLock()

    init(socketPath: String) {
        self.socketPath = socketPath
    }

    func connect() -> Bool {
        socket = Darwin.socket(AF_UNIX, SOCK_STREAM, 0)
        guard socket >= 0 else { return false }

        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)

        withUnsafeMutablePointer(to: &addr.sun_path) { ptr in
            socketPath.withCString { cstr in
                _ = strcpy(UnsafeMutableRawPointer(ptr).assumingMemoryBound(to: CChar.self), cstr)
            }
        }

        let result = withUnsafePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sockPtr in
                Darwin.connect(socket, sockPtr, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }

        connected = result == 0
        return connected
    }

    func send(_ event: NetworkFlowEvent) {
        lock.lock()
        defer { lock.unlock() }
        guard connected else { return }

        do {
            let encoder = JSONEncoder()
            encoder.dateEncodingStrategy = .iso8601
            let data = try encoder.encode(event)
            var fullData = data
            fullData.append(0x0A) // newline delimiter

            fullData.withUnsafeBytes { ptr in
                _ = Darwin.send(socket, ptr.baseAddress!, fullData.count, 0)
            }
        } catch {
            NSLog("ConductorNetworkExtension: failed to encode event: \(error)")
        }
    }

    func disconnect() {
        lock.lock()
        defer { lock.unlock() }
        if socket >= 0 {
            Darwin.close(socket)
            socket = -1
        }
        connected = false
    }

    /// Read commands from the conductor daemon (ADD_PID / REMOVE_PID)
    func readCommands(pidTracker: PIDTracker) {
        guard connected else { return }

        DispatchQueue.global(qos: .utility).async { [weak self] in
            guard let self = self else { return }
            var buffer = [UInt8](repeating: 0, count: 4096)
            var lineBuffer = ""

            while self.connected {
                let bytesRead = Darwin.recv(self.socket, &buffer, buffer.count, 0)
                if bytesRead <= 0 {
                    break
                }

                lineBuffer += String(bytes: buffer[0..<bytesRead], encoding: .utf8) ?? ""

                while let newlineIndex = lineBuffer.firstIndex(of: "\n") {
                    let line = String(lineBuffer[lineBuffer.startIndex..<newlineIndex]).trimmingCharacters(in: .whitespaces)
                    lineBuffer = String(lineBuffer[lineBuffer.index(after: newlineIndex)...])

                    if line.hasPrefix("ADD_PID:"), let pid = Int32(line.dropFirst(8)) {
                        pidTracker.addPID(pid)
                        NSLog("ConductorNetworkExtension: tracking PID \(pid)")
                    } else if line.hasPrefix("REMOVE_PID:"), let pid = Int32(line.dropFirst(11)) {
                        pidTracker.removePID(pid)
                        NSLog("ConductorNetworkExtension: untracking PID \(pid)")
                    }
                }
            }
        }
    }
}

// MARK: - Filter Data Provider

class FilterDataProvider: NEFilterDataProvider {
    private let pidTracker = PIDTracker()
    private var ipcClient: IPCClient?

    override func startFilter(completionHandler: @escaping (Error?) -> Void) {
        NSLog("ConductorNetworkExtension: starting filter")

        // Connect to conductor daemon
        ipcClient = IPCClient(socketPath: NetFilterConfig.socketPath)
        if ipcClient?.connect() == true {
            NSLog("ConductorNetworkExtension: connected to daemon")
            ipcClient?.readCommands(pidTracker: pidTracker)
        } else {
            NSLog("ConductorNetworkExtension: warning - could not connect to daemon at \(NetFilterConfig.socketPath)")
        }

        // Apply filter settings - inspect all traffic, allow by default
        let filterSettings = NEFilterSettings(rules: nil, defaultAction: .filterData)
        apply(filterSettings) { error in
            if let error = error {
                NSLog("ConductorNetworkExtension: failed to apply filter settings: \(error)")
            }
            completionHandler(error)
        }
    }

    override func stopFilter(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        NSLog("ConductorNetworkExtension: stopping filter (reason: \(reason.rawValue))")
        ipcClient?.disconnect()
        completionHandler()
    }

    override func handleNewFlow(_ flow: NEFilterFlow) -> NEFilterNewFlowVerdict {
        guard let socketFlow = flow as? NEFilterSocketFlow,
              let remote = socketFlow.remoteEndpoint as? NWHostEndpoint else {
            return .allow()
        }

        // Get PID from the source app audit token
        let pid = flow.sourceAppAuditToken.map { token -> Int32 in
            var token = token
            return withUnsafePointer(to: &token) { ptr in
                // audit_token_to_pid extracts PID from the audit token
                audit_token_to_pid(ptr.pointee)
            }
        } ?? -1

        // Only monitor tracked PIDs — allow everything else immediately
        guard pidTracker.isTracked(pid) else {
            return .allow()
        }

        let localEndpoint = socketFlow.localEndpoint as? NWHostEndpoint
        let isTCP = socketFlow.socketProtocol == IPPROTO_TCP
        let eventType = isTCP ? "net_connect" : "net_send"

        let event = NetworkFlowEvent(
            type: eventType,
            timestamp: Date(),
            pid: pid,
            remoteAddr: remote.hostname,
            remotePort: UInt16(remote.port) ?? 0,
            localAddr: localEndpoint?.hostname ?? "",
            localPort: UInt16(localEndpoint?.port ?? "0") ?? 0,
            protocol: isTCP ? "tcp" : "udp",
            hostname: flow.url?.host ?? remote.hostname,
            allowed: true
        )

        ipcClient?.send(event)

        // Allow by default; blocking policy will be implemented via daemon commands
        return .allow()
    }
}
