import Foundation
import Darwin

enum UnixSocketError: LocalizedError {
    case invalidPath
    case socketFailed(Int32)
    case connectFailed(Int32)
    case writeFailed(Int32)
    case readFailed(Int32)
    case emptyResponse
    case responseTooLarge
    case httpError(Int, String)

    var errorDescription: String? {
        switch self {
        case .invalidPath: return "Invalid Unix socket path"
        case .socketFailed(let e): return "socket() failed: \(String(cString: strerror(e)))"
        case .connectFailed(let e): return "Cannot connect to gdg daemon: \(String(cString: strerror(e)))"
        case .writeFailed(let e): return "write() failed: \(String(cString: strerror(e)))"
        case .readFailed(let e): return "read() failed: \(String(cString: strerror(e)))"
        case .emptyResponse: return "Empty response from gdg daemon"
        case .responseTooLarge: return "Response exceeded 2 MB safety cap"
        case .httpError(let code, let body): return "HTTP \(code): \(body)"
        }
    }
}

/// Zero-dependency HTTP/1.1 client over POSIX AF_UNIX domain socket (~/.local/run/gdg.sock).
struct UnixSocketClient {
    let socketPath: String
    private static let maxResponseBytes = 2 * 1024 * 1024 // 2 MB cap

    func request(method: String, path: String, body: Data? = nil) throws -> Data {
        let fd = Darwin.socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else {
            throw UnixSocketError.socketFailed(errno)
        }
        defer { Darwin.close(fd) }

        var noSigPipe: Int32 = 1
        setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &noSigPipe, socklen_t(MemoryLayout<Int32>.size))

        var tv = timeval(tv_sec: 3, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))

        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let pathBytes = socketPath.utf8CString
        let maxLen = MemoryLayout.size(ofValue: addr.sun_path)
        guard pathBytes.count <= maxLen else {
            throw UnixSocketError.invalidPath
        }
        withUnsafeMutablePointer(to: &addr.sun_path) { ptr in
            ptr.withMemoryRebound(to: CChar.self, capacity: maxLen) { dest in
                for i in 0..<pathBytes.count {
                    dest[i] = pathBytes[i]
                }
            }
        }

        let addrLen = socklen_t(MemoryLayout<sockaddr_un>.size)
        let connRes = withUnsafePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sockPtr in
                Darwin.connect(fd, sockPtr, addrLen)
            }
        }
        guard connRes == 0 else {
            throw UnixSocketError.connectFailed(errno)
        }

        var reqHeader = "\(method) \(path) HTTP/1.1\r\nHost: unix\r\nConnection: close\r\n"
        if let body = body {
            reqHeader += "Content-Type: application/json\r\nContent-Length: \(body.count)\r\n"
        }
        reqHeader += "\r\n"

        var payload = Data(reqHeader.utf8)
        if let body = body {
            payload.append(body)
        }

        try payload.withUnsafeBytes { rawBuf in
            guard let base = rawBuf.baseAddress else { return }
            var totalSent = 0
            while totalSent < payload.count {
                let n = Darwin.write(fd, base.advanced(by: totalSent), payload.count - totalSent)
                if n < 0 {
                    if errno == EINTR { continue }
                    throw UnixSocketError.writeFailed(errno)
                }
                if n == 0 {
                    throw UnixSocketError.writeFailed(EPIPE)
                }
                totalSent += n
            }
        }

        var response = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while true {
            let n = Darwin.read(fd, &buffer, buffer.count)
            if n > 0 {
                if response.count + n > Self.maxResponseBytes {
                    throw UnixSocketError.responseTooLarge
                }
                response.append(buffer, count: n)
            } else if n == 0 {
                break
            } else {
                if errno == EINTR { continue }
                throw UnixSocketError.readFailed(errno)
            }
        }

        guard !response.isEmpty else {
            throw UnixSocketError.emptyResponse
        }

        let separator = Data("\r\n\r\n".utf8)
        guard let range = response.range(of: separator) else {
            throw UnixSocketError.emptyResponse
        }
        let headerData = response[..<range.lowerBound]
        var bodyData = Data(response[range.upperBound...])

        let headerStr = String(data: headerData, encoding: .utf8) ?? ""
        let headerLines = headerStr.split(separator: "\r\n")
        let statusLine = headerLines.first ?? ""
        let parts = statusLine.split(separator: " ")
        let statusCode = parts.count >= 2 ? (Int(parts[1]) ?? 500) : 500

        let isChunked = headerLines.dropFirst().contains { line in
            line.lowercased().hasPrefix("transfer-encoding:") && line.lowercased().contains("chunked")
        }
        if isChunked {
            bodyData = decodeChunked(bodyData)
        }

        guard (200...299).contains(statusCode) else {
            let msg = String(data: bodyData, encoding: .utf8) ?? ""
            throw UnixSocketError.httpError(statusCode, msg.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        return bodyData
    }

    private func decodeChunked(_ raw: Data) -> Data {
        var out = Data()
        let crlf = Data("\r\n".utf8)
        var cursor = raw.startIndex
        while cursor < raw.endIndex {
            guard let lineEnd = raw.range(of: crlf, in: cursor..<raw.endIndex) else { break }
            let sizeStr = String(data: raw[cursor..<lineEnd.lowerBound], encoding: .utf8)?
                .split(separator: ";").first?
                .trimmingCharacters(in: .whitespaces) ?? ""
            guard let chunkSize = Int(sizeStr, radix: 16), chunkSize > 0 else { break }
            let dataStart = lineEnd.upperBound
            let dataEnd = min(dataStart + chunkSize, raw.endIndex)
            out.append(raw[dataStart..<dataEnd])
            cursor = min(dataEnd + 2, raw.endIndex)
        }
        return out
    }
}
