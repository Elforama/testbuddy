package dev.testbuddy.agent

import android.view.KeyEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class Issue598Test {
    private val clock = FakeClock(10_000)
    private val injector = FakeInjector(density = 2f)
    private val field = FakeField(nativePlainText = true, selectionStart = 0, selectionEnd = 0)
    private val input = Input(injector, clock, compose = { it === field }) { field }
    private val events = Events(FakeProbe(), clock)

    private fun char(k: Key): Char? = when (k.code) {
        in KeyEvent.KEYCODE_A..KeyEvent.KEYCODE_Z -> 'a' + (k.code - KeyEvent.KEYCODE_A)
        in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 -> '0' + (k.code - KeyEvent.KEYCODE_0)
        KeyEvent.KEYCODE_SPACE -> ' '
        else -> null
    }

    private fun type(value: String, cursor: Int) {
        field.value = value
        field.selectionStart = cursor
        field.selectionEnd = cursor
    }

    private fun save(value: String) {
        if (value == field.value) return
        field.value = value
        field.selectionStart = minOf(field.selectionStart, value.length)
        field.selectionEnd = minOf(field.selectionEnd, value.length)
    }

    private fun savedLate(lagMs: (Int) -> Long, keyMs: Long = 4, dropOn: Int = 0) {
        var saves = 0
        var keys = 0
        injector.onKey = { k ->
            if (k.action == KeyEvent.ACTION_DOWN && ++keys != dropOn) {
                clock.advance(keyMs)
                val at = field.selectionStart
                val now = when (k.code) {
                    KeyEvent.KEYCODE_DEL -> if (at > 0) field.value.removeRange(at - 1, at) to at - 1 else field.value to at
                    else -> char(k)?.let { field.value.substring(0, at) + it + field.value.substring(at) to at + 1 }
                }
                if (now != null) {
                    type(now.first, now.second)
                    clock.postDelayed({ save(now.first) }, lagMs(++saves))
                }
            }
        }
    }

    private fun typesWhole(text: String) {
        val outcome = runCatching { input.typeChecked(text, events, ci = true) }
        clock.advance(5_000)
        assertEquals(text, field.value)
        assertTrue("typing failed: ${outcome.exceptionOrNull()?.message}", outcome.getOrNull() == true)
    }

    @Test
    fun testIssue598AComposeFieldThatSavesItsTextLateGetsEveryKey() {
        savedLate({ 40 })
        typesWhole("qa test biz")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesItsTextLateGetsALongTextWithDigits() {
        savedLate({ 60 })
        typesWhole("qa happy path 1797457203882")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesItsTextLateGetsFiftyOneKeysOfOneKind() {
        savedLate({ 40 })
        typesWhole("a".repeat(51))
    }

    @Test
    fun testIssue598AComposeFieldWhoseSaveLagGrowsUnderLoadGetsEveryKey() {
        savedLate({ n -> if (n < 4) 10 else 250 })
        typesWhole("qa test biz")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesItsTextLateIsTypedOneKeyAtATime() {
        savedLate({ 40 })
        typesWhole("qa test biz")
        assertEquals(11, injector.keys.count { it.event.action == KeyEvent.ACTION_DOWN })
    }

    @Test
    fun testIssue598AComposeFieldThatSavesTwoHundredMsLateUnderSlowKeysGetsEveryKey() {
        savedLate({ 200 }, keyMs = 20)
        typesWhole("qa test biz")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesAHundredFiftyMsLateUnderSlowKeysGetsEveryKey() {
        savedLate({ 150 }, keyMs = 30)
        typesWhole("qa test biz")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesAHundredMsLateUnderSlowKeysGetsALongText() {
        savedLate({ 100 }, keyMs = 25)
        typesWhole("qa happy path 1797457203882")
    }

    @Test
    fun testIssue598AKeyThatNeverShowsInAFieldSeenSavingLateIsTypedAgain() {
        savedLate({ 150 }, dropOn = 5)
        typesWhole("qa test biz")
        assertEquals("repaired", input.lastTyping)
    }

    @Test
    fun testIssue598ASpaceLostWhileNoSaveShowedLateIsTypedAgain() {
        savedLate({ 10 }, dropOn = 8)
        typesWhole("qa test biz")
        assertEquals("repaired", input.lastTyping)
    }

    @Test
    fun testIssue598ALastKeyLostWhileNoSaveShowedLateIsTypedAgain() {
        savedLate({ 10 }, dropOn = 11)
        typesWhole("qa test biz")
        assertEquals("repaired", input.lastTyping)
    }

    @Test
    fun testIssue598ALastKeyLostUnderSlowKeysIsTypedAgain() {
        savedLate({ 150 }, keyMs = 30, dropOn = 11)
        typesWhole("qa test biz")
        assertEquals("repaired", input.lastTyping)
    }

    @Test
    fun testIssue598AComposeFieldThatSavesSixHundredMsLateUnderSlowKeysGetsEveryKey() {
        savedLate({ 600 }, keyMs = 40)
        typesWhole("qa test biz")
    }

    @Test
    fun testIssue598AComposeFieldThatSavesNineHundredMsLateGetsALongText() {
        savedLate({ 900 }, keyMs = 30)
        typesWhole("qa happy path 1797457203882")
    }

    @Test
    fun testIssue598AKeyAnsweredWithAnUnseenTextMissingKeysIsRepaired() {
        var keys = 0
        injector.onKey = { k ->
            if (k.action == KeyEvent.ACTION_DOWN) {
                keys++
                clock.advance(4)
                val at = field.selectionStart
                when {
                    keys == 11 -> type("qa testbi", 9)
                    k.code == KeyEvent.KEYCODE_DEL -> if (at > 0) type(field.value.removeRange(at - 1, at), at - 1)
                    else -> char(k)?.let { type(field.value.substring(0, at) + it + field.value.substring(at), at + 1) }
                }
            }
        }
        typesWhole("qa test biz")
        assertEquals("repaired", input.lastTyping)
    }

    @Test
    fun testIssue598AnEraseInAComposeFieldThatSavesItsTextLateLeavesItEmpty() {
        erasesWhole(lagMs = 150, keyMs = 20)
    }

    @Test
    fun testIssue598AnEraseInAComposeFieldThatSavesItsTextSlowlyUnderSlowKeysLeavesItEmpty() {
        erasesWhole(lagMs = 400, keyMs = 80)
    }

    @Test
    fun testIssue598AnEraseInAComposeFieldThatSavesItsTextSoonLeavesItEmpty() {
        erasesWhole(lagMs = 30, keyMs = 5)
    }

    private fun erasesWhole(lagMs: Long, keyMs: Long) {
        type("qa test biz", 11)
        injector.onKey = { k ->
            if (k.action == KeyEvent.ACTION_DOWN && k.code == KeyEvent.KEYCODE_DEL) {
                clock.advance(keyMs)
                val at = field.selectionStart
                if (at > 0) {
                    val v = field.value.removeRange(at - 1, at)
                    type(v, at - 1)
                    clock.postDelayed({ save(v) }, lagMs)
                }
            }
        }
        val outcome = runCatching { input.erase(20, events, ci = true) }
        clock.advance(5_000)
        assertEquals("", field.value)
        assertTrue("erase failed: ${outcome.exceptionOrNull()?.message}", outcome.isSuccess)
    }

    @Test
    fun testIssue598AComposeFieldThatSavesAtOnceStaysFast() {
        savedLate({ 0 }, keyMs = 0)
        val start = clock.now
        typesWhole("qa happy path 1797457203882")
        assertTrue("took ${clock.now - 5_000 - start} ms", clock.now - 5_000 - start < 27 * 2 * Input.STABLE_MS)
    }
}
