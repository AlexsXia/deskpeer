import Foundation

public enum SignalEvent: Sendable {
    case message(Envelope)
    case closed(Int, String)
    case failed(String)
}

public final class SignalSocket: NSObject, URLSessionWebSocketDelegate, @unchecked Sendable {
    private var task: URLSessionWebSocketTask?
    private var session: URLSession?
    private var continuation: AsyncStream<SignalEvent>.Continuation?
    private var openContinuation: CheckedContinuation<Void, Error>?
    private var connectTimeoutWorkItem: DispatchWorkItem?
    private var pingTask: Task<Void, Never>?
    private let lock = NSLock()
    private var closed = false

    public let events: AsyncStream<SignalEvent>

    private override init() {
        var captured: AsyncStream<SignalEvent>.Continuation?
        self.events = AsyncStream<SignalEvent> { cont in
            captured = cont
        }
        self.continuation = captured
        super.init()
    }

    public static func connect(url: URL, token: String, userAgent: String = "DeskPeer-iOS/0.0.43") async throws -> SignalSocket {
        let socket = SignalSocket()
        let config = URLSessionConfiguration.default
        // Keep long-lived signaling WebSockets open beyond URLSession's idle request window.
        config.timeoutIntervalForRequest = 60
        config.timeoutIntervalForResource = 0
        let session = URLSession(configuration: config, delegate: socket, delegateQueue: nil)
        socket.session = session

        var request = URLRequest(url: url)
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue(Wire.subprotocol, forHTTPHeaderField: "Sec-WebSocket-Protocol")
        request.setValue(userAgent, forHTTPHeaderField: "User-Agent")

        let task = session.webSocketTask(with: request)
        socket.task = task

        try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
            let timeoutItem = DispatchWorkItem { [weak socket] in
                guard let socket else { return }
                let timedOutCont: CheckedContinuation<Void, Error>? = socket.withLock {
                    guard let c = socket.openContinuation else { return nil }
                    socket.openContinuation = nil
                    socket.connectTimeoutWorkItem = nil
                    socket.closed = true
                    return c
                }
                guard let timedOutCont else { return }
                task.cancel(with: .goingAway, reason: nil)
                socket.finishAndInvalidate()
                timedOutCont.resume(throwing: ApiException(status: 0, code: "ws_timeout", message: CoreL10n.t("信令服务器连接超时")))
            }
            socket.withLock {
                socket.openContinuation = cont
                socket.connectTimeoutWorkItem = timeoutItem
            }
            DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + 15, execute: timeoutItem)
            task.resume()
        }

        socket.listenLoop()
        socket.startPingLoop()
        return socket
    }

    public func send(_ envelope: Envelope) async throws {
        guard let task else { return }
        let data = try Wire.encoder.encode(envelope)
        let text = String(decoding: data, as: UTF8.self)
        try await task.send(.string(text))
    }

    public func close(code: URLSessionWebSocketTask.CloseCode = .normalClosure, reason: String = "bye") {
        let already: Bool = withLock {
            let prev = closed
            closed = true
            connectTimeoutWorkItem?.cancel()
            connectTimeoutWorkItem = nil
            return prev
        }
        guard !already else { return }
        pingTask?.cancel()
        pingTask = nil
        task?.cancel(with: code, reason: Data(reason.utf8))
        finishAndInvalidate()
    }

    private func withLock<T>(_ body: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return body()
    }

    private func finishAndInvalidate() {
        let (cont, sess) = withLock { () -> (AsyncStream<SignalEvent>.Continuation?, URLSession?) in
            let c = continuation
            continuation = nil
            let s = session
            session = nil
            task = nil
            pingTask?.cancel()
            pingTask = nil
            return (c, s)
        }
        cont?.finish()
        // Break URLSession's strong retain cycle on its delegate once the socket terminates.
        sess?.invalidateAndCancel()
    }

    private func startPingLoop() {
        let ping = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 20_000_000_000)
                guard !Task.isCancelled, let self else { return }
                let (isClosed, activeTask) = self.withLock { (self.closed, self.task) }
                if isClosed || activeTask == nil { return }
                activeTask?.sendPing { _ in }
            }
        }
        withLock {
            if closed {
                ping.cancel()
            } else {
                pingTask = ping
            }
        }
    }

    private func listenLoop() {
        let activeTask = withLock { task }
        activeTask?.receive { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let message):
                switch message {
                case .string(let text):
                    if let data = text.data(using: .utf8),
                       let env = try? Wire.decoder.decode(Envelope.self, from: data) {
                        self.continuation?.yield(.message(env))
                    } else {
                        self.continuation?.yield(.failed("Malformed signaling message"))
                    }
                case .data(let data):
                    if let env = try? Wire.decoder.decode(Envelope.self, from: data) {
                        self.continuation?.yield(.message(env))
                    } else {
                        self.continuation?.yield(.failed("Malformed signaling binary message"))
                    }
                @unknown default:
                    break
                }
                self.listenLoop()
            case .failure(let error):
                let isClosed = self.withLock {
                    let prev = self.closed
                    self.closed = true
                    return prev
                }
                if !isClosed {
                    self.continuation?.yield(.failed(error.localizedDescription))
                }
                self.finishAndInvalidate()
            }
        }
    }

    public func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didOpenWithProtocol protocol: String?
    ) {
        let cont: CheckedContinuation<Void, Error>? = withLock {
            connectTimeoutWorkItem?.cancel()
            connectTimeoutWorkItem = nil
            let c = openContinuation
            openContinuation = nil
            return c
        }
        cont?.resume()
    }

    public func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didCloseWith closeCode: URLSessionWebSocketTask.CloseCode,
        reason: Data?
    ) {
        let reasonStr = reason.map { String(decoding: $0, as: UTF8.self) } ?? ""
        let wasClosed = withLock {
            let prev = closed
            closed = true
            connectTimeoutWorkItem?.cancel()
            connectTimeoutWorkItem = nil
            return prev
        }
        if !wasClosed {
            continuation?.yield(.closed(closeCode.rawValue, reasonStr))
        }
        finishAndInvalidate()
    }

    public func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        let (cont, isClosed): (CheckedContinuation<Void, Error>?, Bool) = withLock {
            connectTimeoutWorkItem?.cancel()
            connectTimeoutWorkItem = nil
            let c = openContinuation
            openContinuation = nil
            let prev = closed
            if c != nil || error != nil {
                closed = true
            }
            return (c, prev)
        }
        if let cont {
            finishAndInvalidate()
            cont.resume(throwing: error ?? ApiException(status: 0, code: "ws_closed_before_open", message: "WebSocket closed before opening"))
            return
        }
        if !isClosed, let error {
            continuation?.yield(.failed(error.localizedDescription))
        }
        finishAndInvalidate()
    }
}
