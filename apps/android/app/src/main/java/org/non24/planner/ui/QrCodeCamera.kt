package org.non24.planner.ui

import androidx.camera.compose.CameraXViewfinder
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.core.SurfaceRequest
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.lifecycle.awaitInstance
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.LuminanceSource
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import java.util.concurrent.Executors
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.awaitCancellation

/**
 * The camera, only while this is on screen, reading QR Codes here on the phone.
 * No picture is kept, and none leaves it.
 */
@Composable
internal fun QrCodeCamera(onRead: (String) -> Unit, onNoCamera: () -> Unit, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val owner = LocalLifecycleOwner.current
    val read by rememberUpdatedState(onRead)
    val without by rememberUpdatedState(onNoCamera)
    val main = remember(context) { ContextCompat.getMainExecutor(context) }
    var surface by remember { mutableStateOf<SurfaceRequest?>(null) }
    LaunchedEffect(owner) {
        val thread = Executors.newSingleThreadExecutor()
        var camera: ProcessCameraProvider? = null
        try {
            camera = ProcessCameraProvider.awaitInstance(context)
            val preview = Preview.Builder().build().apply { setSurfaceProvider { surface = it } }
            val reader = QrCodeReader()
            val analysis = ImageAnalysis.Builder()
                .setResolutionSelector(ResolutionSelector.Builder().setResolutionStrategy(
                    // Fine enough for a QR Code across a desk, and still quick to read.
                    ResolutionStrategy(android.util.Size(1280, 720), ResolutionStrategy.FALLBACK_RULE_CLOSEST_HIGHER_THEN_LOWER),
                ).build())
                .build()
            analysis.setAnalyzer(thread) { frame ->
                frame.use { reader.read(it.luminance())?.let { text -> main.execute { read(text) } } }
            }
            val side = if (camera.hasCamera(CameraSelector.DEFAULT_BACK_CAMERA)) CameraSelector.DEFAULT_BACK_CAMERA else CameraSelector.DEFAULT_FRONT_CAMERA
            camera.unbindAll()
            camera.bindToLifecycle(owner, side, preview, analysis)
            awaitCancellation()
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            without()
        } finally {
            camera?.unbindAll()
            thread.shutdown()
        }
    }
    surface?.let { CameraXViewfinder(surfaceRequest = it, modifier = modifier) }
}

/** The brightness of a frame, which is all a QR Code needs. */
private fun ImageProxy.luminance(): LuminanceSource {
    val plane = planes[0]
    val bytes = ByteArray(plane.buffer.remaining()).also(plane.buffer::get)
    return PlanarYUVLuminanceSource(bytes, plane.rowStride, height, 0, 0, width, height, false)
}

/** Reads the QR Code in a picture, or nothing when there is none. */
internal class QrCodeReader {
    private val reader = MultiFormatReader().apply {
        setHints(mapOf(DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE), DecodeHintType.TRY_HARDER to true))
    }

    fun read(picture: LuminanceSource): String? = try {
        reader.decodeWithState(BinaryBitmap(HybridBinarizer(picture))).text
    } catch (_: ReaderException) {
        null
    } finally {
        reader.reset()
    }
}
