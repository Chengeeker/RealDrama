package dev.chengeeker.refresh

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.*
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.pullToRefresh
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.yield

private enum class RefreshPhase { Idle, Loading, Success, Failure }

private class RefreshSession {
    var phase by mutableStateOf(RefreshPhase.Idle)
    var updated by mutableStateOf<String?>(null)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReadingRefresh(
    isRefreshing: Boolean,
    onRefresh: () -> Unit,
    modifier: Modifier = Modifier,
    topInset: Dp = 0.dp,
    failed: Boolean = false,
    enabled: Boolean = true,
    compact: Boolean = false,
    contentAlignment: Alignment = Alignment.TopStart,
    reportResult: Boolean = true,
    resetKey: Any? = Unit,
    content: @Composable BoxScope.() -> Unit,
) {
    val pull = key(resetKey) { rememberPullToRefreshState() }
    val session = remember(resetKey) { RefreshSession() }
    val busy by rememberUpdatedState(isRefreshing)
    val error by rememberUpdatedState(failed)
    val showResult by rememberUpdatedState(reportResult)
    val active = session.phase != RefreshPhase.Idle
    LaunchedEffect(session, active) {
        if (!active) return@LaunchedEffect

        withFrameNanos { }
        yield()
        withFrameNanos { }
        snapshotFlow { busy }.first { !it }
        if (showResult) {
            if (error) session.phase = RefreshPhase.Failure
            else {
                session.updated = SimpleDateFormat("H:mm", Locale.getDefault()).format(Date())
                session.phase = RefreshPhase.Success
            }
            delay(1000)
        }
        session.phase = RefreshPhase.Idle
    }
    val height = if (compact) 52.dp else 70.dp
    val px = with(LocalDensity.current) { height.toPx() }
    val pulling by remember(pull) { derivedStateOf { pull.distanceFraction > 0f } }
    val armed by remember(pull) { derivedStateOf { pull.distanceFraction >= 1f } }
    val allowed = enabled && !isRefreshing
    Box(modifier.clipToBounds().pullToRefresh(
        isRefreshing = active, state = pull, enabled = allowed || active, threshold = height,
        onRefresh = {
            if (allowed && session.phase == RefreshPhase.Idle) {
                session.phase = RefreshPhase.Loading
                onRefresh()
            }
        },
    ), contentAlignment = contentAlignment) {

        Box(Modifier.graphicsLayer { translationY = pull.distanceFraction * px },
            contentAlignment = contentAlignment, content = content)
        if (pulling || active) key(session) {
            Box(Modifier.matchParentSize().padding(top = topInset).clipToBounds()) {
                Box(Modifier.fillMaxWidth().height(height).graphicsLayer {
                    val distance = pull.distanceFraction
                    translationY = ((distance - 1f) * px).coerceAtMost(0f) / 2f
                    alpha = distance.coerceIn(0f, 1f)
                }, contentAlignment = Alignment.Center) {
                    RefreshStatus(session.phase, armed, if (compact) null else session.updated)
                }
            }
        }
    }
}

@Composable
private fun RefreshStatus(phase: RefreshPhase, armed: Boolean, updated: String?) {
    val angle by animateFloatAsState(if (armed) -180f else 0f, tween(200), label = "refresh arrow")
    val color = MaterialTheme.colorScheme.onSurface
    val label = when (phase) {
        RefreshPhase.Idle -> if (armed) "释放立即刷新" else "下拉刷新"
        RefreshPhase.Loading -> "正在刷新..."
        RefreshPhase.Success -> "刷新成功"
        RefreshPhase.Failure -> "刷新失败"
    }
    Row(Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
        verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(24.dp), contentAlignment = Alignment.Center) {
            AnimatedContent(phase, transitionSpec = {
                (fadeIn(tween(300)) + scaleIn(tween(300))).togetherWith(fadeOut(tween(200)) + scaleOut(tween(200)))
            }, label = "refresh state") { state ->
                if (state == RefreshPhase.Loading) {
                    CircularProgressIndicator(Modifier.size(20.dp), color = color, strokeWidth = 2.dp)
                } else Canvas(Modifier.size(24.dp).graphicsLayer {
                    rotationZ = if (state == RefreshPhase.Idle) angle else 0f
                }) {
                    val stroke = 2.dp.toPx()
                    fun line(x: Int, y: Int, endX: Int, endY: Int) = drawLine(color,
                        androidx.compose.ui.geometry.Offset(x.dp.toPx(), y.dp.toPx()),
                        androidx.compose.ui.geometry.Offset(endX.dp.toPx(), endY.dp.toPx()), stroke, StrokeCap.Round)
                    when (state) {
                        RefreshPhase.Idle -> { line(12, 4, 12, 20); line(5, 13, 12, 20); line(19, 13, 12, 20) }
                        RefreshPhase.Success -> { line(4, 12, 9, 17); line(9, 17, 20, 6) }
                        else -> { drawCircle(color, 9.dp.toPx(), style = Stroke(stroke)); line(12, 7, 12, 12); line(12, 16, 12, 16) }
                    }
                }
            }
        }
        Spacer(Modifier.width(16.dp))
        Column {
            Text(label, color = color, style = MaterialTheme.typography.titleMedium)
            if (updated != null && LocalDensity.current.fontScale <= 1.25f) {
                Text("最后更新于 $updated", Modifier.padding(top = 4.dp),
                    color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}
