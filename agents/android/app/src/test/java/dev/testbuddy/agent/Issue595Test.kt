package dev.testbuddy.agent

import android.view.KeyEvent
import android.view.accessibility.AccessibilityEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class Issue595Test {
    private val clock = FakeClock(10_000)
    private val injector = FakeInjector(density = 2f)
    private val field = FakeField(nativePlainText = true, selectionStart = 0, selectionEnd = 0, packageName = "com.app")
    private val input = Input(injector, clock, compose = { it === field }) { field }
    private val events = Events(FakeProbe(), clock)
    private val typed = ArrayList<Char>()

    private fun char(k: Key): Char? = when (k.code) {
        in KeyEvent.KEYCODE_A..KeyEvent.KEYCODE_Z -> 'a' + (k.code - KeyEvent.KEYCODE_A)
        KeyEvent.KEYCODE_SPACE -> ' '
        else -> null
    }

    private fun put(text: String) {
        val at = field.selectionStart
        field.value = field.value.substring(0, at) + text + field.value.substring(at)
        field.selectionStart = at + text.length
        field.selectionEnd = at + text.length
    }

    private fun composeField(live: Boolean = false, race: (Char, Int) -> String?) {
        injector.onKey = { k ->
            if (k.action == KeyEvent.ACTION_DOWN) {
                if (k.code == KeyEvent.KEYCODE_DEL) {
                    val at = field.selectionStart
                    if (at > 0) {
                        field.value = field.value.removeRange(at - 1, at)
                        field.selectionStart = at - 1
                        field.selectionEnd = at - 1
                    }
                } else {
                    val ch = char(k)
                    if (ch != null) {
                        typed += ch
                        race(ch, typed.size)?.let(::put)
                    }
                }
                if (live) events.onEvent(UiEvent(AccessibilityEvent.TYPE_VIEW_TEXT_SELECTION_CHANGED, "com.app", null))
            }
        }
    }

    private fun dels() = injector.keys.count { it.event.code == KeyEvent.KEYCODE_DEL && it.event.action == KeyEvent.ACTION_DOWN }

    @Test
    fun testIssue595AComposeFieldThatLostAKeyIsRepaired() {
        val text = "a".repeat(51)
        composeField(live = true) { ch, n -> if (n == 30) null else ch.toString() }
        assertTrue(input.typeChecked(text, events)!!)
        clock.advance(1_000)
        assertEquals(text, field.value)
        assertEquals("repaired", input.lastTyping)
        assertEquals(0, dels())
    }

    @Test
    fun testIssue595AComposeFieldThatMovedAKeyIsRepaired() {
        var held: Char? = null
        composeField { ch, n ->
            when {
                ch == 'e' && n == 8 -> { held = ch; null }
                ch == 'p' && held != null -> "p$held".also { held = null }
                else -> ch.toString()
            }
        }
        assertTrue(input.typeChecked("my closed shop", events)!!)
        clock.advance(1_000)
        assertEquals("my closed shop", field.value)
        assertEquals("repaired", input.lastTyping)
        assertEquals(1, dels())
    }

    @Test
    fun testIssue595AComposeFieldThatCapsItsTextPassesWithoutARepair() {
        val text = "a".repeat(51)
        composeField { ch, _ -> if (field.value.length >= 50) null else ch.toString() }
        assertTrue(input.typeChecked(text, events)!!)
        clock.advance(1_000)
        assertEquals("a".repeat(50), field.value)
        assertEquals(0, dels())
    }

    @Test
    fun testIssue595AComposeFieldThatTypedEveryKeyIsNotTouched() {
        composeField { ch, _ -> ch.toString() }
        assertTrue(input.typeChecked("my closed shop", events)!!)
        assertEquals("my closed shop", field.value)
        assertEquals("paced", input.lastTyping)
        assertTrue(clock.now - 10_000L < 14 * 2 * Input.STABLE_MS)
        assertEquals(14, injector.keys.count { it.event.action == KeyEvent.ACTION_DOWN })
    }

    @Test
    fun testIssue595AComposeFieldThatClearsItselfIsNotTypedAgain() {
        composeField { ch, n -> if (n == 6) { field.value = ""; field.selectionStart = 0; field.selectionEnd = 0; null } else ch.toString() }
        assertTrue(input.typeChecked("abcdef", events)!!)
        clock.advance(1_000)
        assertEquals("", field.value)
        assertEquals(6, injector.keys.count { it.event.action == KeyEvent.ACTION_DOWN })
        assertEquals("paced", input.lastTyping)
    }

    @Test
    fun testIssue595AComposeFieldThatTurnsWordsIntoChipsIsNotTypedAgain() {
        composeField { ch, _ -> if (ch == ' ') { field.value = ""; field.selectionStart = 0; field.selectionEnd = 0; null } else ch.toString() }
        assertTrue(input.typeChecked("foo bar", events)!!)
        clock.advance(1_000)
        assertEquals("bar", field.value)
        assertEquals(7, injector.keys.count { it.event.action == KeyEvent.ACTION_DOWN })
    }

    @Test
    fun testIssue595AComposeFieldThatFiltersSeveralKeysTypesTheFilteredKeyAgainOnlyOnce() {
        composeField { ch, _ -> if (ch == 'x') null else ch.toString() }
        assertTrue(input.typeChecked("axbxcx", events)!!)
        assertTrue("took ${clock.now - 10_000L} ms", clock.now - 10_000L < 5 * (Input.ACK_MS + Input.FIRST_KEY_MS))
        assertEquals("abc", field.value)
        assertEquals(7, injector.keys.count { it.event.action == KeyEvent.ACTION_DOWN })
    }

    @Test
    fun testIssue595AComposeFieldBehindLongerThanTheCapFailsRatherThanPassingWithAKeyTwice() {
        val text = "a".repeat(10)
        composeField { ch, n ->
            if (n == 10) { clock.postDelayed({ put(ch.toString()) }, 500); null } else ch.toString()
        }
        val outcome = runCatching { input.typeChecked(text, events) }
        clock.advance(2_000)
        if (field.value != text) {
            val e = outcome.exceptionOrNull()
            assertTrue("a field left at \"${field.value}\" passed", e is IllegalStateException)
            assertTrue(e!!.message, e.message!!.contains("typing lost keys"))
        }
    }

    @Test
    fun testIssue595AComposeFieldThatInsertsItsOwnCharactersIsNotTouched() {
        composeField { ch, n -> if (n == 4) "-$ch" else ch.toString() }
        assertTrue(input.typeChecked("abcdef", events)!!)
        clock.advance(1_000)
        assertEquals("abc-def", field.value)
        assertEquals(0, dels())
        assertEquals("paced", input.lastTyping)
    }
}
