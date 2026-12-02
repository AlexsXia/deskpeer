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

    public static func connect(url: URL, token: String, userAgent: String = "DeskPeer-iOS/0.0.39") async throws -> SignalSocket {
        let socket = SignalSocket()
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 15
        let session = URLSession(configuration: config, delegate: socket, delegateQueue: nil)
        socket.session = session

        var request = URLRequest(url: url)
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue(Wire.subprotocol, forHTTPHeaderField: "Sec-WebSocket-Protocol")
        request.setValue(userAgent, forHTTPHeaderField: "User-Agent")

        let task = session.webSocketTask(with: request)
        socket.task = task

        try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
            socket.lock.lock()
            socket.openContinuation = cont
            socket.lock.unlock()
            task.resume()
        }

        socket.listenLoop()
        return socket
    }

    public func send(_ envelope: Envelope) async throws {
        guard let task else { return }
        let data = try Wire.encoder.encode(envelope)
        let text = String(decoding: data, as: UTF8.self)
        try await task.send(.string(text))
    }

    public func close(code: URLSessionWebSocketTask.CloseCode = .normalClosure, reason: String = "bye") {
        lock.lock()
        let already = closed
        closed = true
        lock.unlock()
        guard !already else { return }
        task?.cancel(with: code, reason: Data(reason.utf8))
        continuation?.finish()
        session?.invalidateAndCancel()
    }

    private func listenLoop() {
        task?.receive { [weak self] result in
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
                self.lock.lock()
                let isClosed = self.closed
                self.lock.unlock()
                if !isClosed {
                    self.continuation?.yield(.failed(error.localizedDescription))
                }
                self.continuation?.finish()
            }
        }
    }

    public func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didOpenWithProtocol protocol: String?
    ) {
        lock.lock()
        let cont = openContinuation
        openContinuation = nil
        lock.unlock()
        cont?.resume()
    }

    public func urlSession(
        _ session: URLSession,
        webSocketTask: URLSessionWebSocketTask,
        didCloseWith closeCode: URLSessionWebSocketTask.CloseCode,
        reason: Data?
    ) {
        let reasonStr = reason.map { String(decoding: $0, as: UTF8.self) } ?? ""
        continuation?.yield(.closed(closeCode.rawValue, reasonStr))
        continuation?.finish()
    }

    public func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didCompleteWithError error: Error?
    ) {
        lock.lock()
        let cont = openContinuation
        openContinuation = nil
        let isClosed = closed
        lock.unlock()
        if let cont {
            cont.resume(throwing: error ?? ApiException(status: 0, code: "ws_closed_before_open", message: "WebSocket closed before opening"))
            return
        }
        guard let error, !isClosed else { return }
        continuation?.yield(.failed(error.localizedDescription))
        continuation?.finish()
    }
}
