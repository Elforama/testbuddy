import Foundation

final class IdleWait {
    typealias Schedule = (_ afterNs: UInt64, _ work: @escaping () -> Void) -> Void

    private let lock = NSLock()
    private var finished = false
    private let now: () -> UInt64
    private let schedule: Schedule
    private let done: (Bool) -> Void

    init(now: @escaping () -> UInt64, schedule: @escaping Schedule, done: @escaping (Bool) -> Void) {
        self.now = now
        self.schedule = schedule
        self.done = done
    }

    var isFinished: Bool { lock.lock(); defer { lock.unlock() }; return finished }

    func cap(afterMs ms: Int) {
        schedule(UInt64(max(ms, 0)) * 1_000_000) { [self] in finish(false) }
    }

    func finish(_ idle: Bool) {
        lock.lock()
        if finished { lock.unlock(); return }
        finished = true
        lock.unlock()
        done(idle)
    }

    func untilNotBusy(_ busyUntil: @escaping () -> UInt64) {
        if isFinished { return }
        let until = busyUntil(), t = now()
        if until <= t { finish(true); return }
        schedule(until - t) { [self] in untilNotBusy(busyUntil) }
    }
}
