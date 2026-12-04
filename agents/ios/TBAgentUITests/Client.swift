import Foundation
import Darwin

final class Client {
    let fd: Int32
    private let writeLock = NSLock()
    private var closed = false

    init(fd: Int32) { self.fd = fd }

    @discardableResult
    func send(_ line: [UInt8], bin: Data? = nil) -> Bool {
        writeLock.lock()
        defer { writeLock.unlock() }
        if closed { return false }
        var buf = line
        buf.append(0x0A)
        if !writeAll(buf) { closed = true; return false }
        if let bin, !bin.isEmpty {
            let ok = bin.withUnsafeBytes { raw -> Bool in
                writeAll(UnsafeRawBufferPointer(start: raw.baseAddress, count: raw.count))
            }
            if !ok { closed = true; return false }
        }
        return true
    }

    private func writeAll(_ bytes: [UInt8]) -> Bool {
        bytes.withUnsafeBytes { writeAll($0) }
    }

    private func writeAll(_ p: UnsafeRawBufferPointer) -> Bool {
        var sent = 0
        while sent < p.count {
            let r = Darwin.send(fd, p.baseAddress! + sent, p.count - sent, 0)
            if r <= 0 {
                if r < 0 && errno == EINTR { continue }
                return false
            }
            sent += r
        }
        return true
    }

    func close() {
        writeLock.lock()
        if !closed { closed = true; shutdown(fd, SHUT_RDWR) }
        writeLock.unlock()
    }

    private func stopWriting() {
        writeLock.lock()
        closed = true
        writeLock.unlock()
    }

    func readLines(_ onLine: (Data) -> Void, ended: () -> Void = {}) {
        var buf = Data()
        var chunk = [UInt8](repeating: 0, count: 64 * 1024)
        while true {
            let n = chunk.withUnsafeMutableBytes { recv(fd, $0.baseAddress!, $0.count, 0) }
            if n < 0 && errno == EINTR { continue }
            if n <= 0 { break }
            buf.append(chunk, count: n)
            while let nl = buf.firstIndex(of: 0x0A) {
                let line = buf[buf.startIndex..<nl]
                if !line.isEmpty { onLine(Data(line)) }
                buf.removeSubrange(buf.startIndex...nl)
            }
        }
        stopWriting()
        ended()
        Darwin.close(fd)
    }
}
