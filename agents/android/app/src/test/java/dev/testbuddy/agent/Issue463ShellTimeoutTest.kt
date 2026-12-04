package dev.testbuddy.agent

import android.view.MotionEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class Issue463ShellTimeoutTest {
    private fun timed(timeoutMs: Int): Pair<ShellResult, Long> {
        val started = System.nanoTime()
        val res = Shell.run("sleep 5", timeoutMs)
        return res to (System.nanoTime() - started) / 1_000_000
    }

    @Test(timeout = 20_000)
    fun aZeroTimeoutEndsTheCommandInsteadOfWaitingForIt() {
        val (res, tookMs) = timed(0)
        assertTrue("timedOut=${res.timedOut}", res.timedOut)
        assertEquals(-1, res.code)
        assertTrue("returned $tookMs ms after the start", tookMs < 1_500)
    }

    @Test(timeout = 20_000)
    fun aNegativeTimeoutEndsTheCommandInsteadOfThrowing() {
        for (timeout in listOf(-1, Int.MIN_VALUE)) {
            val (res, tookMs) = timed(timeout)
            assertTrue("timeout $timeout: timedOut=${res.timedOut}", res.timedOut)
            assertEquals(-1, res.code)
            assertTrue("timeout $timeout: returned $tookMs ms after the start", tookMs < 1_500)
        }
    }

    private class StrictSleep(private val fake: FakeClock) : Clock by fake {
        override fun sleep(ms: Long) {
            require(ms >= 0) { "timeout value is negative" }
            fake.sleep(ms)
        }
    }

    @Test
    fun aPressWithANegativeHoldStillLiftsTheFinger() {
        val injector = FakeInjector(density = 2f)
        val input = Input(injector, StrictSleep(FakeClock(10_000))) { null }
        input.press(5f, 5f, -1)
        val actions = injector.touches.map { it.event.action }
        assertEquals(listOf(MotionEvent.ACTION_DOWN, MotionEvent.ACTION_UP), actions)
    }

    @Test
    fun theWaitsReturnAtOnceForAZeroOrNegativeTimeout() {
        for (timeout in listOf(0, -1, Int.MIN_VALUE)) {
            val clock = FakeClock(1_000)
            val probe = FakeProbe().apply { activePkg = "com.launcher" }
            val events = Events(probe, clock)
            assertFalse(events.awaitPackage("com.app", timeout))
            assertFalse(events.awaitCondition(timeout) { false })
            events.awaitQuiet(timeout)
            events.awaitSettled(events.seq, timeout, timeout)
            assertEquals("timeout $timeout", 1_000L, clock.now)
        }
    }
}
