package org.non24.planner

import android.Manifest
import android.graphics.Rect
import android.os.Build
import android.os.SystemClock
import android.util.Log
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.filters.SdkSuppress
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * TalkBack reads the accessibility tree. The test emulator has no TalkBack, so
 * this walks that tree itself on the setup's first pages and each destination, as
 * the desktop's screens were swept: every screen has a heading to move to, and
 * everything that can be tapped or switched says what it is and is large enough
 * to touch.
 *
 * It needs Android 14: without a screen reader on, Compose sends no change
 * events, so the tree must be read afresh each time (UiAutomation.clearCache).
 */
@RunWith(AndroidJUnit4::class)
@SdkSuppress(minSdkVersion = Build.VERSION_CODES.UPSIDE_DOWN_CAKE)
class ScreenAccessibilityTest {
    private val automation = InstrumentationRegistry.getInstrumentation().uiAutomation
    private val density =
        InstrumentationRegistry.getInstrumentation().targetContext.resources.displayMetrics.density

    @Test
    fun everyScreenHasHeadingsAndNamedControlsLargeEnoughToTouch() {
        val app = InstrumentationRegistry.getInstrumentation().targetContext.packageName
        automation.grantRuntimePermission(app, Manifest.permission.CAMERA) // Or Android's own question is in front.
        ActivityScenario.launch(MainActivity::class.java).use {
            val shown = settled()
            if (find(shown, "Now") == null) throughTheSetup(shown)
            for (destination in listOf("Now", "Plan", "Log", "Doses", "Settings")) check(destination, open(destination))
        }
    }

    // A new phone starts with the setup. Only a freshly installed app shows it.
    private fun throughTheSetup(first: List<AccessibilityNodeInfo>) {
        check("The first page", first)
        check("Scanning", press("Connect to my computer"))
        check("Typing the code", press("Type the code instead"))
        press("Scan the QR Code instead")
        press("Back")
        press("Look around with sample data")
    }

    // The whole screen, a page at a time, as TalkBack scrolls it: what is
    // scrolled out of view is not in the tree.
    private fun check(screen: String, first: List<AccessibilityNodeInfo>) {
        val headings = linkedSetOf<String>()
        val nameless = linkedSetOf<String>()
        // The largest each control was seen: one cut by a page's edge is whole on
        // the next.
        val targets = mutableMapOf<String, Pair<Float, Float>>()
        var nodes = first
        var pages = 1
        while (true) {
            headings += headings(nodes)
            for (control in nodes.filter { it.isClickable || it.isCheckable || it.isEditable }) {
                val bounds = Rect().also(control::getBoundsInScreen)
                val name = spoken(control)
                if (name.isBlank()) nameless += "${control.className} at ${bounds.toShortString()}"
                // A filled field is read by its value, which names nothing;
                // TalkBack then says what it is from its hint or the label it
                // holds.
                if (control.isEditable && control.hintText.isNullOrBlank() && childrenSpoken(control).isBlank()) {
                    nameless += "a field holding \"${control.text}\" at ${bounds.toShortString()}"
                }
                if (!control.isVisibleToUser) continue
                val key = "${control.className} $name"
                val (width, height) = targets[key] ?: (0f to 0f)
                targets[key] = maxOf(width, bounds.width() / density) to maxOf(height, bounds.height() / density)
            }
            val scroller = nodes.firstOrNull { scrollForward in it.actionList } ?: break
            if (pages == MAX_PAGES || !scroller.performAction(scrollForward.id)) break
            nodes = settled()
            pages++
        }
        val smallest = targets.minByOrNull { (_, size) -> minOf(size.first, size.second) }
        Log.i(TAG, "$screen, $pages pages, headings: $headings, smallest target: $smallest")
        assertTrue("$screen has no heading", headings.isNotEmpty())
        assertEquals("$screen has controls with no name", emptyList<String>(), nameless.toList())
        // The design's smallest target (ui-ux-design.md, "Touch targets").
        val small = targets
            .filter { (_, size) -> size.first < MIN_TARGET_DP || size.second < MIN_TARGET_DP }
            .map { (control, size) -> "$control ${size.first.toInt()}x${size.second.toInt()}dp" }
        assertEquals("$screen has targets under ${MIN_TARGET_DP}dp", emptyList<String>(), small)
    }

    private fun find(nodes: List<AccessibilityNodeInfo>, label: String) =
        nodes.lastOrNull { (it.isClickable || it.isSelected) && spoken(it).equals(label, ignoreCase = true) }

    // With the action TalkBack's double tap sends.
    private fun press(label: String): List<AccessibilityNodeInfo> {
        var shown = settled()
        // While the camera reads something, the page waits for what comes of it.
        val patience = SystemClock.uptimeMillis() + 15_000
        while (find(shown, label)?.isEnabled == false && SystemClock.uptimeMillis() < patience) shown = settled()
        val button = find(shown, label) ?: error("Nothing to press named $label, only ${shown.filter { it.isClickable }.map(::spoken)}")
        assertTrue("$label did nothing", button.performAction(AccessibilityNodeInfo.ACTION_CLICK))
        return settled(changedFrom = headings(shown))
    }

    // Opens a destination from the bar along the bottom, and reads it once it has
    // settled. The one shown is selected, not clickable.
    private fun open(label: String): List<AccessibilityNodeInfo> {
        val shown = settled()
        val tab = find(shown, label) ?: error("No destination named $label")
        return if (tab.isSelected) shown else press(label)
    }

    // Compose sends no events to wait on, and a destination fades in over the
    // one it leaves: read until the headings have changed and the tree has held
    // still for a second.
    private fun settled(changedFrom: List<String>? = null): List<AccessibilityNodeInfo> {
        val deadline = SystemClock.uptimeMillis() + 15_000
        var last: List<String>? = null
        var stillSince = 0L
        while (SystemClock.uptimeMillis() < deadline) {
            val nodes = nodes()
            val snapshot = nodes.map { "${it.className}|${it.text}|${it.contentDescription}|${it.isSelected}" }
            val now = SystemClock.uptimeMillis()
            if (snapshot != last) {
                last = snapshot
                stillSince = now
            } else if (now - stillSince >= 1_000 && headings(nodes) != changedFrom) {
                return nodes
            }
            SystemClock.sleep(200)
        }
        error("The screen did not settle")
    }

    private fun nodes(): List<AccessibilityNodeInfo> {
        automation.clearCache()
        val all = mutableListOf<AccessibilityNodeInfo>()
        fun walk(node: AccessibilityNodeInfo) {
            all += node
            for (index in 0 until node.childCount) node.getChild(index)?.let(::walk)
        }
        walk(automation.rootInActiveWindow ?: error("No window to read"))
        return all
    }

    private fun headings(nodes: List<AccessibilityNodeInfo>) = nodes.filter { it.isHeading }.map(::spoken)

    // What a screen reader says for a node: its description, its text or its
    // hint, and otherwise what its children say.
    private fun spoken(node: AccessibilityNodeInfo): String {
        val own = listOf(node.contentDescription, node.text, node.hintText)
            .firstOrNull { !it.isNullOrBlank() }
        return own?.toString() ?: childrenSpoken(node)
    }

    private fun childrenSpoken(node: AccessibilityNodeInfo): String =
        (0 until node.childCount)
            .mapNotNull(node::getChild)
            .joinToString(" ", transform = ::spoken)
            .trim()

    private companion object {
        const val TAG = "ScreenAccessibility"
        const val MAX_PAGES = 12
        const val MIN_TARGET_DP = 44f
        val scrollForward: AccessibilityNodeInfo.AccessibilityAction =
            AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_FORWARD
    }
}
