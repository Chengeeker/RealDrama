package dev.chengeeker.refresh

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.dp
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = android.app.Application::class, qualifiers = "zh-rCN-w360dp-h800dp-mdpi")
class ReadingRefreshTest {
    val ui = createAndroidComposeRule<ComponentActivity>()
    private val register = org.junit.rules.TestRule { base, _ -> object : org.junit.runners.model.Statement() {
        override fun evaluate() {
            val context = androidx.test.core.app.ApplicationProvider.getApplicationContext<android.content.Context>()
            org.robolectric.Shadows.shadowOf(context.packageManager).addActivityIfNotPresent(android.content.ComponentName(context, ComponentActivity::class.java))
            base.evaluate()
        }
    } }
    @get:Rule val rules: org.junit.rules.TestRule = org.junit.rules.RuleChain.outerRule(register).around(ui)

    private val page get() = ui.onNodeWithTag("feed")
    private fun top() = ui.onNodeWithText("First").getUnclippedBoundsInRoot().top.value
    private fun drag(distance: Float, release: Boolean = true) {
        page.performTouchInput {
            down(Offset(center.x, 112f))
            repeat(8) { moveBy(Offset(0f, distance / 8), 24L) }
            if (release) up()
        }
        ui.mainClock.advanceTimeBy(96)
    }

    @Test fun contentTracksPullAndKeepsTheResultBelowTheFixedBar() {
        var requests = 0
        var busy by mutableStateOf(true)
        var error by mutableStateOf(false)
        ui.setContent {
            MaterialTheme {
                ReadingRefresh(busy, { requests++; busy = true }, Modifier.fillMaxSize(),
                    topInset = 80.dp, failed = error, enabled = !busy) {
                    LazyColumn(Modifier.fillMaxSize().testTag("feed"), contentPadding = PaddingValues(top = 80.dp)) {
                        item { Text("First", Modifier.height(120.dp)) }
                        items(12) { Text("Row $it", Modifier.height(80.dp)) }
                    }
                }
            }
        }
        ui.onNodeWithText("正在刷新...").assertDoesNotExist()
        val start = top()
        ui.runOnIdle { busy = false }
        ui.mainClock.autoAdvance = false
        ui.mainClock.advanceTimeBy(160)
        drag(76f, false)
        assertTrue(top() > start)
        ui.onNodeWithText("下拉刷新").assertExists()
        page.performTouchInput { up() }
        ui.mainClock.advanceTimeBy(700)
        assertEquals(0, requests)
        assertEquals(start, top(), 1f)
        drag(300f, false)
        ui.onNodeWithText("释放立即刷新").assertIsDisplayed()
        assertEquals(0, requests)
        page.performTouchInput { up() }
        ui.mainClock.advanceTimeBy(550)
        assertEquals(1, requests)
        assertEquals(start + 70, top(), 2f)
        assertTrue(ui.onNodeWithText("正在刷新...").getUnclippedBoundsInRoot().top.value >= start)
        drag(300f)
        assertEquals(1, requests)
        ui.runOnIdle { error = true; busy = false }
        ui.mainClock.advanceTimeBy(390)
        ui.onNodeWithText("刷新失败").assertIsDisplayed()
        ui.onNodeWithText("最后更新于", substring = true).assertDoesNotExist()
        ui.mainClock.advanceTimeBy(1600)
        assertEquals(start, top(), 1f)
        ui.runOnIdle { error = false }
        drag(300f)
        ui.mainClock.advanceTimeBy(300)
        ui.runOnIdle { busy = false }
        ui.mainClock.advanceTimeBy(350)
        ui.onNodeWithText("刷新成功").assertIsDisplayed()
        ui.onNodeWithText("最后更新于", substring = true).assertIsDisplayed()
        ui.mainClock.advanceTimeBy(1600)
        assertEquals(start, top(), 1f)
        assertEquals(2, requests)
    }

    @Test fun compactImmediateResultIsScopedToItsPageAndDoesNotReplaceTheList() {
        var requests = 0
        val pageKey = mutableStateOf("one")
        var composed = ""
        var mounts = 0
        ui.setContent {
            MaterialTheme {
                val page = pageKey.value
                SideEffect { composed = page }
                ReadingRefresh(false, { requests++ }, Modifier.fillMaxSize(), compact = true, resetKey = page) {
                    DisposableEffect(Unit) { mounts++; onDispose {} }
                    LazyColumn(Modifier.fillMaxSize().testTag("feed")) {
                        item { Text("First", Modifier.height(120.dp)) }
                    }
                }
            }
        }
        val start = top()
        ui.mainClock.autoAdvance = false
        drag(295f)
        ui.mainClock.advanceTimeBy(480)
        assertEquals(1, requests)
        assertEquals(start + 52, top(), 2f)
        ui.onNodeWithText("刷新成功").assertIsDisplayed()
        ui.onNodeWithText("最后更新于", substring = true).assertDoesNotExist()
        ui.runOnIdle { androidx.compose.runtime.snapshots.Snapshot.withMutableSnapshot { pageKey.value = "two" } }
        ui.mainClock.advanceTimeBy(240)
        assertEquals("two", composed)
        ui.onNodeWithText("刷新成功").assertDoesNotExist()
        assertEquals(start, top(), 1f)
        assertEquals(1, mounts)
    }
}
