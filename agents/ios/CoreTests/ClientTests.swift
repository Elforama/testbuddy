import XCTest
import Darwin
@testable import TBAgentCore

final class ClientTests: XCTestCase {
    private var listener: Int32 = -1
    private var port: UInt16 = 0

    override func setUp() {
        super.setUp()
        listener = socket(AF_INET, SOCK_STREAM, 0)
        var addr = loopback(0)
        _ = withUnsafePointer(to: &addr) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.bind(listener, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) } }
        Darwin.listen(listener, 8)
        var len = socklen_t(MemoryLayout<sockaddr_in>.size)
        _ = withUnsafeMutablePointer(to: &addr) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { getsockname(listener, $0, &len) } }
        port = UInt16(bigEndian: addr.sin_port)
    }

    override func tearDown() {
        Darwin.close(listener)
        super.tearDown()
    }

    private func loopback(_ port: UInt16) -> sockaddr_in {
        var addr = sockaddr_in()
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_port = port.bigEndian
        addr.sin_addr.s_addr = inet_addr("127.0.0.1")
        return addr
    }

    private func dial() -> Int32 {
        let s = socket(AF_INET, SOCK_STREAM, 0)
        var addr = loopback(port)
        _ = withUnsafePointer(to: &addr) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.connect(s, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) } }
        var tv = timeval(tv_sec: 1, tv_usec: 0)
        setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        return s
    }

    private func received(_ s: Int32) -> String {
        var buf = [UInt8](repeating: 0, count: 256)
        let n = recv(s, &buf, buf.count, 0)
        return n > 0 ? String(decoding: buf[0..<n], as: UTF8.self) : ""
    }

    private func readUntilEOF(_ c: Client) {
        let done = DispatchSemaphore(value: 0)
        Thread { c.readLines { _ in }; done.signal() }.start()
        XCTAssertEqual(done.wait(timeout: .now() + 5), .success, "the reader did not see the host leave")
    }

    func testIssue464AReplyFromADroppedConnectionDoesNotReachTheNextConnectionOnTheSameFd() {
        let hostA = dial()
        let old = Client(fd: accept(listener, nil, nil))
        Darwin.close(hostA)
        readUntilEOF(old)

        let hostB = dial()
        defer { Darwin.close(hostB) }
        let newFd = accept(listener, nil, nil)
        defer { Darwin.close(newFd) }
        XCTAssertEqual(newFd, old.fd, "the next connection did not reuse the dropped connection's fd")

        let sent = old.send(Array(#"{"id":1,"ok":true,"stale":"reply from old connection"}"#.utf8))
        XCTAssertFalse(sent, "a send on a dropped connection said it was delivered")
        XCTAssertEqual(received(hostB), "", "the next connection received a reply from the dropped one")
    }

    func testIssue464ADroppedConnectionIsLetGoBeforeItsFdIsFreed() {
        let hostA = dial()
        let old = Client(fd: accept(listener, nil, nil))
        Darwin.close(hostA)
        var fdHeld = false
        var sendRefused = false
        let done = DispatchSemaphore(value: 0)
        Thread {
            old.readLines({ _ in }, ended: {
                fdHeld = fcntl(old.fd, F_GETFD) != -1
                sendRefused = !old.send(Array("late".utf8))
            })
            done.signal()
        }.start()
        XCTAssertEqual(done.wait(timeout: .now() + 5), .success)
        XCTAssertTrue(fdHeld, "the fd was freed before the connection's holders let it go")
        XCTAssertTrue(sendRefused, "a send was still allowed once the host had left")
        XCTAssertEqual(fcntl(old.fd, F_GETFD), -1, "the dropped connection's fd was never freed")
    }
}
