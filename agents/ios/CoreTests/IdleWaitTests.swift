import XCTest
@testable import TBAgentCore

final class IdleWaitTests: XCTestCase {
    private final class FakeTimeline {
        var nowNs: UInt64 = 0
        private var pending: [(at: UInt64, seq: Int, work: () -> Void)] = []
        private var seq = 0
        private(set) var scheduled = 0

        var pendingCount: Int { pending.count }

        func schedule(_ afterNs: UInt64, _ work: @escaping () -> Void) {
            seq += 1
            scheduled += 1
            pending.append((nowNs + afterNs, seq, work))
        }

        func run(untilMs ms: UInt64) {
            let end = ms * 1_000_000
            while let next = pending.min(by: { ($0.at, $0.seq) < ($1.at, $1.seq) }), next.at <= end {
                pending.removeAll { $0.seq == next.seq }
                nowNs = max(nowNs, next.at)
                next.work()
            }
            nowNs = max(nowNs, end)
        }
    }

    private func makeWait(_ clock: FakeTimeline, _ answers: @escaping (Bool) -> Void) -> IdleWait {
        IdleWait(now: { clock.nowNs }, schedule: { clock.schedule($0, $1) }, done: answers)
    }

    func testIssue465BusyChainStopsOnceTheCapHasFired() {
        let clock = FakeTimeline()
        var answers: [Bool] = []
        let wait = makeWait(clock) { answers.append($0) }
        wait.cap(afterMs: 300)
        wait.untilNotBusy { clock.nowNs + 50_000_000 }
        clock.run(untilMs: 300)
        XCTAssertEqual(answers, [false], "the cap answers not idle")
        let scheduledAtCap = clock.scheduled
        clock.run(untilMs: 5_000)
        XCTAssertEqual(clock.scheduled - scheduledAtCap, 0,
                       "the busy-wait chain kept rescheduling after the cap fired")
        XCTAssertEqual(clock.pendingCount, 0, "work is still queued after the wait finished")
        XCTAssertEqual(answers, [false])
    }

    func testIssue465ManyCappedWaitsLeaveNoChainsBehind() {
        let clock = FakeTimeline()
        var answers = 0
        for _ in 0..<10 {
            let wait = makeWait(clock) { _ in answers += 1 }
            wait.cap(afterMs: 100)
            wait.untilNotBusy { clock.nowNs + 3_000_000_000 }
        }
        clock.run(untilMs: 100)
        XCTAssertEqual(answers, 10)
        clock.run(untilMs: 60_000)
        XCTAssertEqual(clock.pendingCount, 0, "capped waits left busy-wait chains running")
    }

    func testIssue465AChainStartedAfterTheWaitFinishedDoesNothing() {
        let clock = FakeTimeline()
        var answers: [Bool] = []
        let wait = makeWait(clock) { answers.append($0) }
        wait.finish(false)
        wait.untilNotBusy { clock.nowNs + 1_000_000_000 }
        XCTAssertEqual(clock.pendingCount, 0, "a finished wait scheduled a busy poll")
        XCTAssertEqual(answers, [false])
    }

    func testIdleAnswersTrueOnceTheAppIsNoLongerBusy() {
        let clock = FakeTimeline()
        var answers: [Bool] = []
        let wait = makeWait(clock) { answers.append($0) }
        wait.cap(afterMs: 3_000)
        let busyUntil: UInt64 = 200_000_000
        wait.untilNotBusy { busyUntil }
        clock.run(untilMs: 200)
        XCTAssertEqual(answers, [true])
        XCTAssertTrue(wait.isFinished)
        clock.run(untilMs: 10_000)
        XCTAssertEqual(answers, [true], "the cap answered a second time")
        XCTAssertEqual(clock.pendingCount, 0)
    }

    func testANotBusyAppAnswersIdleAtOnce() {
        let clock = FakeTimeline()
        var answers: [Bool] = []
        let wait = makeWait(clock) { answers.append($0) }
        wait.untilNotBusy { 0 }
        XCTAssertEqual(answers, [true])
        XCTAssertEqual(clock.pendingCount, 0)
    }
}
