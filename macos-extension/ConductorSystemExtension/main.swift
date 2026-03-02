// Conductor EndpointSecurity System Extension
// Requires com.apple.developer.endpoint-security.client entitlement

import Foundation
import EndpointSecurity

// MARK: - Configuration

struct ExtensionConfig {
    static let socketPath = "/tmp/conductor-es.sock"
    static let maxMessageSize = 65536
}

// MARK: - Event Types

enum ConductorEventType: String, Codable {
    case fileOpen = "file_open"
    case fileRead = "file_read"
    case fileWrite = "file_write"
    case fileDelete = "file_delete"
    case fileRename = "file_rename"
    case fileCreate = "file_create"
    case netConnect = "net_connect"
    case processExec = "process_exec"
    case processFork = "process_fork"
}

struct ConductorEvent: Codable {
    let type: ConductorEventType
    let timestamp: Date
    let pid: Int32
    let ppid: Int32
    let path: String?
    let path2: String?
    let address: String?
    let port: UInt16?
    let protocol_: String?
    let allowed: Bool

    enum CodingKeys: String, CodingKey {
        case type, timestamp, pid, ppid, path, path2, address, port
        case protocol_ = "protocol"
        case allowed
    }
}

// MARK: - Decision Response

struct DecisionRequest: Codable {
    let eventID: UInt64
    let type: ConductorEventType
    let pid: Int32
    let path: String?
    let address: String?
    let port: UInt16?
}

struct DecisionResponse: Codable {
    let eventID: UInt64
    let allow: Bool
    let reason: String?
}

// MARK: - Tracked PIDs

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

    func removeExited(_ pid: Int32) {
        lock.lock()
        defer { lock.unlock() }
        allPIDs.removeValue(forKey: pid)
    }
}

// MARK: - IPC Client

class IPCClient {
    private var socket: Int32 = -1
    private let socketPath: String
    private var connected = false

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

    func send(_ event: ConductorEvent) {
        guard connected else { return }

        do {
            let data = try JSONEncoder().encode(event)
            var newline = Data([0x0A]) // newline
            var fullData = data
            fullData.append(newline)

            fullData.withUnsafeBytes { ptr in
                _ = Darwin.send(socket, ptr.baseAddress!, fullData.count, 0)
            }
        } catch {
            NSLog("Failed to encode event: \(error)")
        }
    }

    func disconnect() {
        if socket >= 0 {
            Darwin.close(socket)
            socket = -1
        }
        connected = false
    }
}

// MARK: - EndpointSecurity Client

class ESClient {
    private var client: OpaquePointer?
    private let pidTracker = PIDTracker()
    private let ipcClient: IPCClient
    private var defaultPolicy: Bool = true // true = allow by default

    // Paths that should never be blocked (system critical)
    private let protectedPaths = [
        "/System/",
        "/usr/lib/",
        "/private/var/db/",
        "/dev/",
    ]

    // Hosts that should never be blocked
    private let protectedHosts = [
        "127.0.0.1",
        "localhost",
        "::1",
    ]

    init() {
        ipcClient = IPCClient(socketPath: ExtensionConfig.socketPath)
    }

    func start() -> Bool {
        // Connect to conductor daemon
        if !ipcClient.connect() {
            NSLog("Warning: Could not connect to conductor daemon at \(ExtensionConfig.socketPath)")
        }

        // Create ES client
        var client: OpaquePointer?
        let result = es_new_client(&client) { [weak self] client, message in
            self?.handleMessage(client: client, message: message)
        }

        guard result == ES_NEW_CLIENT_RESULT_SUCCESS else {
            NSLog("Failed to create ES client: \(result.rawValue)")
            return false
        }

        self.client = client

        // Subscribe to events
        let events: [es_event_type_t] = [
            ES_EVENT_TYPE_AUTH_OPEN,
            ES_EVENT_TYPE_AUTH_CREATE,
            ES_EVENT_TYPE_AUTH_UNLINK,
            ES_EVENT_TYPE_AUTH_RENAME,
            ES_EVENT_TYPE_NOTIFY_WRITE,
            ES_EVENT_TYPE_AUTH_EXEC,
            ES_EVENT_TYPE_NOTIFY_FORK,
            ES_EVENT_TYPE_NOTIFY_EXIT,
            // Network events (macOS 12+)
            // ES_EVENT_TYPE_AUTH_CONNECT,
        ]

        let subscribeResult = es_subscribe(client!, events, UInt32(events.count))
        guard subscribeResult == ES_RETURN_SUCCESS else {
            NSLog("Failed to subscribe to events: \(subscribeResult.rawValue)")
            return false
        }

        NSLog("EndpointSecurity client started successfully")
        return true
    }

    func stop() {
        if let client = client {
            es_delete_client(client)
        }
        ipcClient.disconnect()
    }

    func addTrackedPID(_ pid: Int32) {
        pidTracker.addPID(pid)
        NSLog("Now tracking PID: \(pid)")
    }

    func removeTrackedPID(_ pid: Int32) {
        pidTracker.removePID(pid)
        NSLog("Stopped tracking PID: \(pid)")
    }

    private func handleMessage(client: OpaquePointer, message: UnsafePointer<es_message_t>) {
        let msg = message.pointee
        let pid = audit_token_to_pid(msg.process.pointee.audit_token)
        let ppid = msg.process.pointee.ppid

        // Handle fork to track child processes
        if msg.event_type == ES_EVENT_TYPE_NOTIFY_FORK {
            let childPID = audit_token_to_pid(msg.event.fork.child.pointee.audit_token)
            pidTracker.addChild(childPID, parent: pid)

            if pidTracker.isTracked(childPID) {
                sendEvent(ConductorEvent(
                    type: .processFork,
                    timestamp: Date(),
                    pid: childPID,
                    ppid: pid,
                    path: nil,
                    path2: nil,
                    address: nil,
                    port: nil,
                    protocol_: nil,
                    allowed: true
                ))
            }
            return
        }

        // Handle exit to clean up tracking
        if msg.event_type == ES_EVENT_TYPE_NOTIFY_EXIT {
            pidTracker.removeExited(pid)
            return
        }

        // Only process events for tracked PIDs
        guard pidTracker.isTracked(pid) else {
            // Auto-allow untracked processes
            if msg.action_type == ES_ACTION_TYPE_AUTH {
                es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            }
            return
        }

        // Process the event
        switch msg.event_type {
        case ES_EVENT_TYPE_AUTH_OPEN:
            handleFileOpen(client: client, message: message, pid: pid, ppid: ppid)

        case ES_EVENT_TYPE_AUTH_CREATE:
            handleFileCreate(client: client, message: message, pid: pid, ppid: ppid)

        case ES_EVENT_TYPE_AUTH_UNLINK:
            handleFileDelete(client: client, message: message, pid: pid, ppid: ppid)

        case ES_EVENT_TYPE_AUTH_RENAME:
            handleFileRename(client: client, message: message, pid: pid, ppid: ppid)

        case ES_EVENT_TYPE_NOTIFY_WRITE:
            handleFileWrite(pid: pid, ppid: ppid, message: message)

        case ES_EVENT_TYPE_AUTH_EXEC:
            handleExec(client: client, message: message, pid: pid, ppid: ppid)

        default:
            if msg.action_type == ES_ACTION_TYPE_AUTH {
                es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            }
        }
    }

    private func handleFileOpen(client: OpaquePointer, message: UnsafePointer<es_message_t>, pid: Int32, ppid: Int32) {
        let msg = message.pointee
        let file = msg.event.open.file.pointee
        let path = String(cString: file.path.data)

        // Always allow protected paths
        if isProtectedPath(path) {
            es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            return
        }

        // Determine if this is a read or write
        let isWrite = (msg.event.open.fflag & O_WRONLY) != 0 || (msg.event.open.fflag & O_RDWR) != 0
        let eventType: ConductorEventType = isWrite ? .fileWrite : .fileRead

        // For now, allow but log
        let allowed = defaultPolicy
        es_respond_auth_result(client, message, allowed ? ES_AUTH_RESULT_ALLOW : ES_AUTH_RESULT_DENY, false)

        sendEvent(ConductorEvent(
            type: eventType,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: path,
            path2: nil,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: allowed
        ))
    }

    private func handleFileCreate(client: OpaquePointer, message: UnsafePointer<es_message_t>, pid: Int32, ppid: Int32) {
        let msg = message.pointee

        var path: String
        switch msg.event.create.destination_type {
        case ES_DESTINATION_TYPE_NEW_PATH:
            let dir = String(cString: msg.event.create.destination.new_path.dir.pointee.path.data)
            let filename = String(cString: msg.event.create.destination.new_path.filename.data)
            path = (dir as NSString).appendingPathComponent(filename)
        case ES_DESTINATION_TYPE_EXISTING_FILE:
            path = String(cString: msg.event.create.destination.existing_file.pointee.path.data)
        default:
            path = "unknown"
        }

        if isProtectedPath(path) {
            es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            return
        }

        let allowed = defaultPolicy
        es_respond_auth_result(client, message, allowed ? ES_AUTH_RESULT_ALLOW : ES_AUTH_RESULT_DENY, false)

        sendEvent(ConductorEvent(
            type: .fileCreate,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: path,
            path2: nil,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: allowed
        ))
    }

    private func handleFileDelete(client: OpaquePointer, message: UnsafePointer<es_message_t>, pid: Int32, ppid: Int32) {
        let msg = message.pointee
        let path = String(cString: msg.event.unlink.target.pointee.path.data)

        if isProtectedPath(path) {
            es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            return
        }

        let allowed = defaultPolicy
        es_respond_auth_result(client, message, allowed ? ES_AUTH_RESULT_ALLOW : ES_AUTH_RESULT_DENY, false)

        sendEvent(ConductorEvent(
            type: .fileDelete,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: path,
            path2: nil,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: allowed
        ))
    }

    private func handleFileRename(client: OpaquePointer, message: UnsafePointer<es_message_t>, pid: Int32, ppid: Int32) {
        let msg = message.pointee
        let sourcePath = String(cString: msg.event.rename.source.pointee.path.data)

        var destPath: String
        switch msg.event.rename.destination_type {
        case ES_DESTINATION_TYPE_NEW_PATH:
            let dir = String(cString: msg.event.rename.destination.new_path.dir.pointee.path.data)
            let filename = String(cString: msg.event.rename.destination.new_path.filename.data)
            destPath = (dir as NSString).appendingPathComponent(filename)
        case ES_DESTINATION_TYPE_EXISTING_FILE:
            destPath = String(cString: msg.event.rename.destination.existing_file.pointee.path.data)
        default:
            destPath = "unknown"
        }

        if isProtectedPath(sourcePath) || isProtectedPath(destPath) {
            es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            return
        }

        let allowed = defaultPolicy
        es_respond_auth_result(client, message, allowed ? ES_AUTH_RESULT_ALLOW : ES_AUTH_RESULT_DENY, false)

        sendEvent(ConductorEvent(
            type: .fileRename,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: sourcePath,
            path2: destPath,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: allowed
        ))
    }

    private func handleFileWrite(pid: Int32, ppid: Int32, message: UnsafePointer<es_message_t>) {
        let msg = message.pointee
        let path = String(cString: msg.event.write.target.pointee.path.data)

        // NOTIFY events don't need a response, just log
        sendEvent(ConductorEvent(
            type: .fileWrite,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: path,
            path2: nil,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: true
        ))
    }

    private func handleExec(client: OpaquePointer, message: UnsafePointer<es_message_t>, pid: Int32, ppid: Int32) {
        let msg = message.pointee
        let path = String(cString: msg.event.exec.target.pointee.executable.pointee.path.data)

        // Always allow system binaries
        if isProtectedPath(path) {
            es_respond_auth_result(client, message, ES_AUTH_RESULT_ALLOW, false)
            return
        }

        let allowed = defaultPolicy
        es_respond_auth_result(client, message, allowed ? ES_AUTH_RESULT_ALLOW : ES_AUTH_RESULT_DENY, false)

        sendEvent(ConductorEvent(
            type: .processExec,
            timestamp: Date(),
            pid: pid,
            ppid: ppid,
            path: path,
            path2: nil,
            address: nil,
            port: nil,
            protocol_: nil,
            allowed: allowed
        ))
    }

    private func isProtectedPath(_ path: String) -> Bool {
        for protected in protectedPaths {
            if path.hasPrefix(protected) {
                return true
            }
        }
        return false
    }

    private func sendEvent(_ event: ConductorEvent) {
        ipcClient.send(event)
    }
}

// MARK: - Main

let esClient = ESClient()

// Set up signal handlers
signal(SIGTERM) { _ in
    esClient.stop()
    exit(0)
}

signal(SIGINT) { _ in
    esClient.stop()
    exit(0)
}

// Parse command line arguments for initial PIDs
let args = CommandLine.arguments
if args.count > 1 {
    for i in 1..<args.count {
        if let pid = Int32(args[i]) {
            esClient.addTrackedPID(pid)
        }
    }
}

// Start the client
guard esClient.start() else {
    NSLog("Failed to start EndpointSecurity client")
    exit(1)
}

NSLog("Conductor EndpointSecurity extension running...")

// Run forever
RunLoop.main.run()
